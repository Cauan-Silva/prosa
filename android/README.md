# Prosa para Android

Um app com o site do Prosa (o mesmo do servidor) numa tela própria, mais o que o WebView não faz sozinho:
pedir **microfone e câmera** para a voz, escolher **arquivos** para os anexos, abrir links de fora no
navegador, abrir **links do Prosa** (convites) direto no app e voltar com o botão de voltar.

**Entrar pelo navegador:** na tela de login do app, o botão abre o Prosa no Chrome; se você já
estiver logado lá, é só tocar em "Entrar no app". O navegador devolve ao app um código pelo link
`prosa://login`, que só vale junto com um segredo gerado no celular (como o PKCE do OAuth), e o app
troca os dois por um login normal (`POST /api/app/codigo` e `POST /api/app/entrar`).

## Como gerar o APK

O GitHub Actions compila (`.github/workflows/android.yml`):

- **Todo push que mexe em `android/`** gera o APK em *Actions → App para Android → Artifacts* (`prosa-android`).
- **Para publicar uma versão** numa Release: `git tag android-v0.1.0` e `git push origin android-v0.1.0`.

Para uma versão nova instalar por cima da antiga, o APK precisa sair sempre com a mesma assinatura.
Gere uma chave uma vez (`keytool -genkeypair -v -keystore prosa.jks -alias prosa -keyalg RSA -keysize 2048 -validity 10000`)
e guarde nos segredos do repositório: `PROSA_KEYSTORE_BASE64` (o arquivo em base64), `PROSA_KEYSTORE_SENHA`,
`PROSA_KEY_ALIAS` e `PROSA_KEY_SENHA`. Sem esses segredos, o APK sai com a chave de depuração da máquina do
GitHub, que muda a cada compilação: aí é preciso desinstalar o app antes de instalar a versão nova.

## Endereço do servidor

O app abre `https://prosa-s4u4.onrender.com`. Se mudar, troque em `MainActivity.java` (`SITE`) e no
`AndroidManifest.xml` (`android:host`).

## Limites

- Compartilhar a tela não funciona no app (o WebView do Android não tem `getDisplayMedia`).
- As notificações do sistema do site não aparecem no app.
- Com o app em segundo plano, o Android pode encerrar a voz depois de um tempo.
