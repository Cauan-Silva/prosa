//! Som da tela compartilhada escolhendo os programas (Windows 10 2004+ e Windows 11).
//!
//! O navegador só sabe gravar o som do computador inteiro, então a voz do Discord (e a
//! das pessoas da própria sala do Prosa) ia junto com a tela. Aqui o Prosa pergunta ao
//! Windows quais programas têm som aberto e grava cada um separado com a captura por
//! processo do Windows ("process loopback"), deixando de fora o Discord e o próprio Prosa.
//! As gravações são misturadas e entregues em pedaços de 20 ms (48 kHz, estéreo, 16 bits).

use std::collections::{HashMap, VecDeque};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread::JoinHandle;
use std::time::{Duration, Instant};

pub const TAXA: u32 = 48_000;
pub const CANAIS: usize = 2;
/// Amostras (dos dois canais) em cada pedaço entregue: 20 ms.
pub const PEDACO: usize = (TAXA as usize / 50) * CANAIS;
/// Quanto cada programa pode acumular antes de jogar fora o mais antigo (atraso máximo).
const MAX_ACUMULADO: usize = PEDACO * 10;
/// Quanto esperar acumular antes de começar a tocar um programa (evita estalos).
const ESPERA_INICIAL: usize = PEDACO * 2;

/// Quais programas entram no som da tela.
#[derive(Clone, Debug, Default)]
pub struct Regra {
    /// Só este programa (nome do executável, ex.: "game.exe"). Vazio = todos.
    pub so: Option<String>,
    /// Programas que nunca entram (nomes de executável). O próprio Prosa nunca entra.
    pub excluir: Vec<String>,
}

#[derive(Clone, Debug, serde::Serialize)]
pub struct Programa {
    /// Nome do executável em minúsculas (ex.: "chrome.exe").
    pub executavel: String,
    /// Se está tocando som agora.
    pub tocando: bool,
}

/// Uma árvore de processos: o processo e o nome de executável de cada antepassado.
#[derive(Clone, Debug)]
pub struct Processo {
    pub pid: u32,
    pub pai: u32,
    pub executavel: String,
}

/// Sobe enquanto o pai for o mesmo programa (o Chrome, o Discord e o próprio Prosa
/// abrem vários processos filhos com o mesmo nome; a raiz representa todos).
pub fn raiz(pid: u32, processos: &HashMap<u32, Processo>) -> u32 {
    let mut atual = pid;
    for _ in 0..32 {
        let Some(p) = processos.get(&atual) else { break };
        match processos.get(&p.pai) {
            Some(pp) if pp.executavel == p.executavel && pp.pid != atual => atual = pp.pid,
            _ => break,
        }
    }
    atual
}

/// Diz se o processo (ou algum antepassado) é o próprio Prosa ou um programa excluído.
pub fn excluido(pid: u32, processos: &HashMap<u32, Processo>, proprio: u32, excluir: &[String]) -> bool {
    let mut atual = pid;
    for _ in 0..32 {
        if atual == proprio {
            return true;
        }
        let Some(p) = processos.get(&atual) else { return false };
        if excluir.iter().any(|e| e == &p.executavel) {
            return true;
        }
        if p.pai == 0 || p.pai == atual {
            return false;
        }
        atual = p.pai;
    }
    false
}

/// Programas que tocam de novo o som de todos os outros (equalizadores e mesas de som
/// virtuais). Gravar um deles traria tudo em dobro, inclusive o que foi excluído.
pub const REMISTURADORES: &[&str] = &[
    "fxsound.exe",
    "voicemeeter.exe",
    "voicemeeter_x64.exe",
    "voicemeeterpro.exe",
    "voicemeeterpro_x64.exe",
    "voicemeeter8.exe",
    "voicemeeter8x64.exe",
    "steelseriessonar.exe",
    "audiorelay.exe",
];

/// Diz se `pid` descende de `ancestral` (sem contar ele mesmo).
fn descende(pid: u32, ancestral: u32, processos: &HashMap<u32, Processo>) -> bool {
    let mut atual = pid;
    for _ in 0..64 {
        let Some(p) = processos.get(&atual) else { return false };
        if p.pai == 0 || p.pai == atual {
            return false;
        }
        if p.pai == ancestral {
            return true;
        }
        atual = p.pai;
    }
    false
}

/// Escolhe quais árvores de processo gravar, a partir dos processos com sessão de som.
///
/// A captura do Windows pega o processo e **todos os que ele abriu**. Por isso uma árvore
/// só entra se nenhum processo excluído estiver dentro dela (o explorer.exe, por exemplo,
/// costuma ser o "pai" do Discord), e uma árvore que já está dentro de outra escolhida
/// não é gravada de novo.
pub fn escolher(sessoes: &[u32], processos: &HashMap<u32, Processo>, proprio: u32, regra: &Regra) -> Vec<u32> {
    let mut excluir: Vec<String> = regra.excluir.iter().map(|e| e.to_lowercase()).collect();
    excluir.extend(REMISTURADORES.iter().map(|e| e.to_string()));
    let so = regra.so.as_ref().map(|s| s.to_lowercase());

    // Processos que não podem entrar de jeito nenhum: o próprio Prosa e os excluídos.
    let proibidos: Vec<u32> = processos
        .values()
        .filter(|p| p.pid == proprio || excluir.contains(&p.executavel))
        .map(|p| p.pid)
        .collect();

    let mut candidatos = Vec::new();
    for &pid in sessoes {
        if pid == 0 || excluido(pid, processos, proprio, &excluir) {
            continue;
        }
        let r = raiz(pid, processos);
        if let Some(so) = &so {
            if processos.get(&r).map(|p| &p.executavel) != Some(so) {
                continue;
            }
        }
        if candidatos.contains(&r) {
            continue;
        }
        if proibidos.iter().any(|&x| descende(x, r, processos)) {
            continue;
        }
        candidatos.push(r);
    }
    let escolhidos: Vec<u32> = candidatos
        .iter()
        .copied()
        .filter(|&c| !candidatos.iter().any(|&outro| outro != c && descende(c, outro, processos)))
        .collect();
    escolhidos
}

/// Mistura o que cada programa gravou num pedaço de 20 ms.
pub struct Misturador {
    fontes: Vec<Fonte>,
}

struct Fonte {
    pid: u32,
    fila: Arc<Mutex<VecDeque<f32>>>,
    vivo: Arc<AtomicBool>,
    tocando: bool,
}

impl Misturador {
    pub fn novo() -> Self {
        Misturador { fontes: Vec::new() }
    }

    pub fn tem(&self, pid: u32) -> bool {
        self.fontes.iter().any(|f| f.pid == pid)
    }

    pub fn adicionar(&mut self, pid: u32, fila: Arc<Mutex<VecDeque<f32>>>, vivo: Arc<AtomicBool>) {
        self.fontes.push(Fonte { pid, fila, vivo, tocando: false });
    }

    /// Tira um pedaço de cada fonte e soma. Fontes cuja gravação acabou somem.
    pub fn pedaco(&mut self) -> Vec<f32> {
        let mut mistura = vec![0f32; PEDACO];
        self.fontes.retain(|f| f.vivo.load(Ordering::Relaxed) || !f.fila.lock().unwrap().is_empty());
        for f in &mut self.fontes {
            let mut fila = f.fila.lock().unwrap();
            if !f.tocando {
                if fila.len() < ESPERA_INICIAL {
                    continue;
                }
                f.tocando = true;
            }
            if fila.len() < PEDACO {
                // acabou o que tinha: toca o resto e espera juntar de novo
                f.tocando = false;
            }
            let n = PEDACO.min(fila.len());
            for (m, a) in mistura.iter_mut().zip(fila.drain(..n)) {
                *m += a;
            }
        }
        for m in &mut mistura {
            *m = m.clamp(-1.0, 1.0);
        }
        mistura
    }
}

/// Guarda o que foi gravado, jogando fora o mais antigo se o atraso passar do limite.
pub fn guardar(fila: &Mutex<VecDeque<f32>>, amostras: impl IntoIterator<Item = f32>) {
    let mut fila = fila.lock().unwrap();
    fila.extend(amostras);
    if fila.len() > MAX_ACUMULADO {
        let sobra = fila.len() - MAX_ACUMULADO;
        fila.drain(..sobra);
    }
}

/// Converte para 16 bits (metade do tamanho para mandar ao site).
pub fn para_i16(amostras: &[f32]) -> Vec<u8> {
    let mut saida = Vec::with_capacity(amostras.len() * 2);
    for a in amostras {
        let v = (a * 32767.0).round() as i16;
        saida.extend_from_slice(&v.to_le_bytes());
    }
    saida
}

/// Uma captura em andamento. Parar (ou soltar) encerra todas as gravações.
pub struct Captura {
    parar: Arc<AtomicBool>,
    mistura: Option<JoinHandle<()>>,
}

impl Captura {
    /// Começa a gravar. `entregar` recebe um pedaço de 20 ms a cada 20 ms (silêncio
    /// quando ninguém toca nada); devolver `false` encerra a captura.
    pub fn iniciar(regra: Regra, entregar: impl FnMut(&[f32]) -> bool + Send + 'static) -> Result<Captura, String> {
        windows_som::suportado()?;
        let parar = Arc::new(AtomicBool::new(false));
        let parar_mistura = parar.clone();
        let mistura = std::thread::Builder::new()
            .name("prosa-som-mistura".into())
            .spawn(move || misturar(regra, parar_mistura, entregar))
            .map_err(|e| e.to_string())?;
        Ok(Captura { parar, mistura: Some(mistura) })
    }

    pub fn parar(mut self) {
        self.encerrar();
    }

    fn encerrar(&mut self) {
        self.parar.store(true, Ordering::Relaxed);
        if let Some(t) = self.mistura.take() {
            let _ = t.join();
        }
    }
}

impl Drop for Captura {
    fn drop(&mut self) {
        self.encerrar();
    }
}

fn misturar(regra: Regra, parar: Arc<AtomicBool>, mut entregar: impl FnMut(&[f32]) -> bool) {
    let _com = windows_som::Com::iniciar();
    let proprio = std::process::id();
    let mut misturador = Misturador::novo();
    let mut gravacoes: Vec<JoinHandle<()>> = Vec::new();
    let mut proxima_busca = Instant::now();
    let mut proximo_pedaco = Instant::now() + Duration::from_millis(20);

    while !parar.load(Ordering::Relaxed) {
        // A cada segundo, procura programas novos tocando som.
        if Instant::now() >= proxima_busca {
            proxima_busca = Instant::now() + Duration::from_secs(1);
            let sessoes = windows_som::processos_com_sessao().unwrap_or_default();
            let processos = windows_som::processos();
            for pid in escolher(&sessoes, &processos, proprio, &regra) {
                if misturador.tem(pid) {
                    continue;
                }
                let fila = Arc::new(Mutex::new(VecDeque::new()));
                let vivo = Arc::new(AtomicBool::new(true));
                misturador.adicionar(pid, fila.clone(), vivo.clone());
                let parar = parar.clone();
                if let Ok(t) = std::thread::Builder::new()
                    .name(format!("prosa-som-{pid}"))
                    .spawn(move || {
                        let _ = windows_som::gravar_processo(pid, &fila, &parar);
                        vivo.store(false, Ordering::Relaxed);
                    })
                {
                    gravacoes.push(t);
                }
            }
        }

        let agora = Instant::now();
        if proximo_pedaco > agora {
            std::thread::sleep(proximo_pedaco - agora);
        }
        proximo_pedaco += Duration::from_millis(20);
        // se atrasou muito (computador travou), recomeça o relógio em vez de correr atrás
        if Instant::now() > proximo_pedaco + Duration::from_millis(200) {
            proximo_pedaco = Instant::now() + Duration::from_millis(20);
        }
        if !entregar(&misturador.pedaco()) {
            break;
        }
    }
    parar.store(true, Ordering::Relaxed);
    for t in gravacoes {
        let _ = t.join();
    }
}

/// Programas com som aberto agora (sem o próprio Prosa), para a pessoa escolher um.
pub fn programas() -> Vec<Programa> {
    let _com = windows_som::Com::iniciar();
    let processos = windows_som::processos();
    let proprio = std::process::id();
    let mut saida: Vec<Programa> = Vec::new();
    for (pid, tocando) in windows_som::sessoes().unwrap_or_default() {
        if pid == 0 || excluido(pid, &processos, proprio, &[]) {
            continue;
        }
        let Some(p) = processos.get(&raiz(pid, &processos)) else { continue };
        match saida.iter_mut().find(|s| s.executavel == p.executavel) {
            Some(s) => s.tocando |= tocando,
            None => saida.push(Programa { executavel: p.executavel.clone(), tocando }),
        }
    }
    saida.sort_by(|a, b| b.tocando.cmp(&a.tocando).then(a.executavel.cmp(&b.executavel)));
    saida
}

#[cfg(windows)]
mod windows_som {
    use std::collections::{HashMap, VecDeque};
    use std::sync::atomic::{AtomicBool, Ordering};
    use std::sync::Mutex;

    use windows::core::{implement, Interface, IUnknown, HRESULT, PCWSTR, PROPVARIANT};
    use windows::Win32::Foundation::{CloseHandle, HANDLE, WAIT_OBJECT_0};
    use windows::Win32::Media::Audio::*;
    use windows::Win32::System::Com::{CoCreateInstance, CoInitializeEx, CoUninitialize, CLSCTX_ALL, COINIT_MULTITHREADED};
    use windows::Win32::System::Diagnostics::ToolHelp::{
        CreateToolhelp32Snapshot, Process32FirstW, Process32NextW, PROCESSENTRY32W, TH32CS_SNAPPROCESS,
    };
    use windows::Win32::System::Threading::{CreateEventW, SetEvent, WaitForSingleObject, INFINITE};

    use super::{guardar, Processo, CANAIS, TAXA};

    /// Liga o COM nesta thread e desliga ao sair.
    pub struct Com(bool);

    impl Com {
        pub fn iniciar() -> Com {
            Com(unsafe { CoInitializeEx(None, COINIT_MULTITHREADED) }.is_ok())
        }
    }

    impl Drop for Com {
        fn drop(&mut self) {
            if self.0 {
                unsafe { CoUninitialize() };
            }
        }
    }

    /// A captura por processo existe a partir do Windows 10 2004: em vez de confiar no
    /// número da versão, tenta abrir a captura do próprio Prosa.
    pub fn suportado() -> Result<(), String> {
        let _com = Com::iniciar();
        abrir(std::process::id())
            .map(|_| ())
            .map_err(|_| "Escolher o som da tela precisa do Windows 10 versão 2004 ou mais novo.".to_string())
    }

    /// Todos os processos: pai e nome do executável (em minúsculas).
    pub fn processos() -> HashMap<u32, Processo> {
        let mut saida = HashMap::new();
        unsafe {
            let Ok(foto) = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0) else { return saida };
            let mut e = PROCESSENTRY32W { dwSize: std::mem::size_of::<PROCESSENTRY32W>() as u32, ..Default::default() };
            let mut ok = Process32FirstW(foto, &mut e).is_ok();
            while ok {
                let fim = e.szExeFile.iter().position(|&c| c == 0).unwrap_or(e.szExeFile.len());
                let executavel = String::from_utf16_lossy(&e.szExeFile[..fim]).to_lowercase();
                saida.insert(e.th32ProcessID, Processo { pid: e.th32ProcessID, pai: e.th32ParentProcessID, executavel });
                ok = Process32NextW(foto, &mut e).is_ok();
            }
            let _ = CloseHandle(foto);
        }
        saida
    }

    /// Sessões de som de todos os dispositivos de saída: (processo, tocando agora).
    pub fn sessoes() -> windows::core::Result<Vec<(u32, bool)>> {
        let mut saida = Vec::new();
        unsafe {
            let enumerador: IMMDeviceEnumerator = CoCreateInstance(&MMDeviceEnumerator, None, CLSCTX_ALL)?;
            let dispositivos = enumerador.EnumAudioEndpoints(eRender, DEVICE_STATE_ACTIVE)?;
            for i in 0..dispositivos.GetCount()? {
                let Ok(dispositivo) = dispositivos.Item(i) else { continue };
                let Ok(gerente) = dispositivo.Activate::<IAudioSessionManager2>(CLSCTX_ALL, None) else { continue };
                let Ok(lista) = gerente.GetSessionEnumerator() else { continue };
                for j in 0..lista.GetCount().unwrap_or(0) {
                    let Ok(sessao) = lista.GetSession(j) else { continue };
                    let Ok(sessao2) = sessao.cast::<IAudioSessionControl2>() else { continue };
                    let estado = sessao.GetState().unwrap_or(AudioSessionStateExpired);
                    if estado == AudioSessionStateExpired {
                        continue;
                    }
                    if let Ok(pid) = sessao2.GetProcessId() {
                        saida.push((pid, estado == AudioSessionStateActive));
                    }
                }
            }
        }
        Ok(saida)
    }

    pub fn processos_com_sessao() -> windows::core::Result<Vec<u32>> {
        Ok(sessoes()?.into_iter().map(|(pid, _)| pid).collect())
    }

    // O #[implement] já declara o objeto como "agile", o que o Windows exige aqui.
    #[implement(IActivateAudioInterfaceCompletionHandler)]
    struct Concluido(HANDLE);

    impl IActivateAudioInterfaceCompletionHandler_Impl for Concluido_Impl {
        fn ActivateCompleted(
            &self,
            _operacao: Option<&IActivateAudioInterfaceAsyncOperation>,
        ) -> windows::core::Result<()> {
            unsafe { SetEvent(self.0) }
        }
    }

    /// PROPVARIANT do tipo BLOB (VT_BLOB = 65), com o mesmo formato na memória que o do
    /// Windows. Só é lido durante a chamada; nada é liberado.
    #[repr(C)]
    struct VarianteBlob {
        vt: u16,
        reservado: [u16; 3],
        tamanho: u32,
        dados: *const u8,
    }

    struct Evento(HANDLE);

    impl Drop for Evento {
        fn drop(&mut self) {
            unsafe {
                let _ = CloseHandle(self.0);
            }
        }
    }

    /// Abre a captura do som da árvore de processos `pid`.
    fn abrir(pid: u32) -> windows::core::Result<IAudioClient> {
        unsafe {
            let parametros = AUDIOCLIENT_ACTIVATION_PARAMS {
                ActivationType: AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK,
                Anonymous: AUDIOCLIENT_ACTIVATION_PARAMS_0 {
                    ProcessLoopbackParams: AUDIOCLIENT_PROCESS_LOOPBACK_PARAMS {
                        TargetProcessId: pid,
                        ProcessLoopbackMode: PROCESS_LOOPBACK_MODE_INCLUDE_TARGET_PROCESS_TREE,
                    },
                },
            };
            let variante = VarianteBlob {
                vt: 65,
                reservado: [0; 3],
                tamanho: std::mem::size_of::<AUDIOCLIENT_ACTIVATION_PARAMS>() as u32,
                dados: &parametros as *const _ as *const u8,
            };
            let pronto = Evento(CreateEventW(None, false, false, PCWSTR::null())?);
            let concluido: IActivateAudioInterfaceCompletionHandler = Concluido(pronto.0).into();
            let operacao = ActivateAudioInterfaceAsync(
                VIRTUAL_AUDIO_DEVICE_PROCESS_LOOPBACK,
                &IAudioClient::IID,
                Some(&variante as *const VarianteBlob as *const PROPVARIANT),
                &concluido,
            )?;
            WaitForSingleObject(pronto.0, INFINITE);
            let mut resultado = HRESULT(0);
            let mut interface: Option<IUnknown> = None;
            operacao.GetActivateResult(&mut resultado, &mut interface)?;
            resultado.ok()?;
            interface.ok_or_else(|| windows::core::Error::from(HRESULT(0x80004005u32 as i32)))?.cast()
        }
    }

    /// Grava o som da árvore de processos `pid` até `parar` ou o processo fechar.
    pub fn gravar_processo(pid: u32, fila: &Mutex<VecDeque<f32>>, parar: &AtomicBool) -> windows::core::Result<()> {
        let _com = Com::iniciar();
        unsafe {
            let cliente = abrir(pid)?;
            let formato = WAVEFORMATEX {
                wFormatTag: WAVE_FORMAT_PCM as u16,
                nChannels: CANAIS as u16,
                nSamplesPerSec: TAXA,
                nAvgBytesPerSec: TAXA * CANAIS as u32 * 2,
                nBlockAlign: CANAIS as u16 * 2,
                wBitsPerSample: 16,
                cbSize: 0,
            };
            cliente.Initialize(
                AUDCLNT_SHAREMODE_SHARED,
                AUDCLNT_STREAMFLAGS_LOOPBACK | AUDCLNT_STREAMFLAGS_EVENTCALLBACK | AUDCLNT_STREAMFLAGS_AUTOCONVERTPCM,
                200_000, // 20 ms, em unidades de 100 ns
                0,
                &formato,
                None,
            )?;
            let chegou = Evento(CreateEventW(None, false, false, PCWSTR::null())?);
            cliente.SetEventHandle(chegou.0)?;
            let captura: IAudioCaptureClient = cliente.GetService()?;
            cliente.Start()?;
            let resultado = (|| -> windows::core::Result<()> {
                while !parar.load(Ordering::Relaxed) {
                    if WaitForSingleObject(chegou.0, 100) != WAIT_OBJECT_0 {
                        continue;
                    }
                    loop {
                        let tamanho = captura.GetNextPacketSize()?;
                        if tamanho == 0 {
                            break;
                        }
                        let mut dados = std::ptr::null_mut();
                        let mut quadros = 0u32;
                        let mut avisos = 0u32;
                        captura.GetBuffer(&mut dados, &mut quadros, &mut avisos, None, None)?;
                        let n = quadros as usize * CANAIS;
                        if avisos & (AUDCLNT_BUFFERFLAGS_SILENT.0 as u32) != 0 || dados.is_null() {
                            guardar(fila, std::iter::repeat_n(0.0, n));
                        } else {
                            let amostras = std::slice::from_raw_parts(dados as *const i16, n);
                            guardar(fila, amostras.iter().map(|&a| a as f32 / 32768.0));
                        }
                        captura.ReleaseBuffer(quadros)?;
                    }
                }
                Ok(())
            })();
            let _ = cliente.Stop();
            resultado
        }
    }
}

#[cfg(not(windows))]
mod windows_som {
    use std::collections::{HashMap, VecDeque};
    use std::sync::atomic::AtomicBool;
    use std::sync::Mutex;

    use super::Processo;

    pub struct Com;
    impl Com {
        pub fn iniciar() -> Com {
            Com
        }
    }
    pub fn suportado() -> Result<(), String> {
        Err("Escolher o som da tela só funciona no Windows.".into())
    }
    pub fn processos() -> HashMap<u32, Processo> {
        HashMap::new()
    }
    pub fn sessoes() -> Result<Vec<(u32, bool)>, ()> {
        Ok(Vec::new())
    }
    pub fn processos_com_sessao() -> Result<Vec<u32>, ()> {
        Ok(Vec::new())
    }
    pub fn gravar_processo(_pid: u32, _fila: &Mutex<VecDeque<f32>>, _parar: &AtomicBool) -> Result<(), ()> {
        Ok(())
    }
}

#[cfg(test)]
mod testes {
    use super::*;

    fn arvore() -> HashMap<u32, Processo> {
        let p = |pid, pai, exe: &str| (pid, Processo { pid, pai, executavel: exe.into() });
        HashMap::from([
            p(1, 0, "explorer.exe"),
            p(10, 1, "discord.exe"),
            p(11, 10, "discord.exe"),
            p(20, 1, "chrome.exe"),
            p(21, 20, "chrome.exe"),
            p(30, 1, "prosa.exe"),
            p(31, 30, "msedgewebview2.exe"),
            p(32, 31, "msedgewebview2.exe"),
            p(40, 1, "jogo.exe"),
        ])
    }

    #[test]
    fn raiz_sobe_ate_o_primeiro_do_mesmo_programa() {
        let a = arvore();
        assert_eq!(raiz(11, &a), 10);
        assert_eq!(raiz(21, &a), 20);
        assert_eq!(raiz(32, &a), 31);
        assert_eq!(raiz(40, &a), 40);
        assert_eq!(raiz(999, &a), 999);
    }

    #[test]
    fn deixa_de_fora_discord_e_o_proprio_prosa() {
        let a = arvore();
        let regra = Regra { so: None, excluir: vec!["Discord.exe".into()] };
        let escolhidos = escolher(&[11, 21, 32, 40, 0], &a, 30, &regra);
        assert_eq!(escolhidos, vec![20, 40]);
    }

    #[test]
    fn nao_grava_arvore_que_contem_o_discord() {
        let mut a = arvore();
        a.insert(50, Processo { pid: 50, pai: 40, executavel: "navegador.exe".into() });
        a.insert(51, Processo { pid: 51, pai: 1, executavel: "fxsound.exe".into() });
        let regra = Regra { so: None, excluir: vec!["discord.exe".into()] };
        // explorer (1) é pai do Discord: fica de fora; o jogo (40) entra e o navegador
        // aberto por ele não é gravado de novo; o FxSound nunca entra.
        assert_eq!(escolher(&[1, 40, 50, 51, 21], &a, 30, &regra), vec![40, 20]);
    }

    #[test]
    fn so_um_programa() {
        let a = arvore();
        let regra = Regra { so: Some("Chrome.exe".into()), excluir: vec![] };
        assert_eq!(escolher(&[11, 21, 40], &a, 30, &regra), vec![20]);
    }

    #[test]
    fn mistura_espera_juntar_e_soma() {
        let mut m = Misturador::novo();
        let (fa, fb) = (Arc::new(Mutex::new(VecDeque::new())), Arc::new(Mutex::new(VecDeque::new())));
        m.adicionar(1, fa.clone(), Arc::new(AtomicBool::new(true)));
        m.adicionar(2, fb.clone(), Arc::new(AtomicBool::new(true)));
        guardar(&fa, std::iter::repeat_n(0.25, PEDACO)); // ainda não juntou o bastante
        assert!(m.pedaco().iter().all(|&a| a == 0.0));
        guardar(&fa, std::iter::repeat_n(0.25, PEDACO * 2));
        guardar(&fb, std::iter::repeat_n(0.9, PEDACO * 2));
        let p = m.pedaco();
        assert_eq!(p.len(), PEDACO);
        assert!(p.iter().all(|&a| a == 1.0)); // 0.25 + 0.9 passa de 1: limitado
    }

    #[test]
    fn fila_nao_passa_do_limite() {
        let fila = Mutex::new(VecDeque::new());
        guardar(&fila, std::iter::repeat_n(0.1, MAX_ACUMULADO + 500));
        assert_eq!(fila.lock().unwrap().len(), MAX_ACUMULADO);
    }

    #[test]
    fn converte_para_16_bits() {
        assert_eq!(para_i16(&[0.0, 1.0, -1.0]), vec![0, 0, 0xff, 0x7f, 0x01, 0x80]);
    }
}
