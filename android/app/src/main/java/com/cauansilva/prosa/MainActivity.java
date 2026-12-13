package com.cauansilva.prosa;

import android.Manifest;
import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Bitmap;
import android.net.Uri;
import android.os.Bundle;
import android.view.View;
import android.webkit.CookieManager;
import android.webkit.PermissionRequest;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebResourceError;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;

import java.util.ArrayList;
import java.util.List;

/**
 * O Prosa para Android: uma tela com o site do Prosa (o mesmo do servidor), mais o que o
 * WebView não faz sozinho: pedir microfone e câmera para a voz, escolher arquivos para os
 * anexos, abrir links de fora no navegador e voltar com o botão de voltar.
 */
public class MainActivity extends Activity {

    static final String SITE = "https://prosa-s4u4.onrender.com";
    static final String HOST = Uri.parse(SITE).getHost();

    private static final int PEDIDO_ARQUIVOS = 1;
    private static final int PEDIDO_PERMISSOES = 2;

    private WebView web;
    private ValueCallback<Uri[]> arquivosPendentes;
    private PermissionRequest permissaoPendente;

    @Override
    protected void onCreate(Bundle estado) {
        super.onCreate(estado);
        web = new WebView(this);
        web.setBackgroundColor(0xFF0B0F2E);
        setContentView(web);

        WebSettings s = web.getSettings();
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setDatabaseEnabled(true);
        s.setMediaPlaybackRequiresUserGesture(false); // sons da interface e áudio da voz
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(true);
        s.setSupportMultipleWindows(false);
        s.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);

        CookieManager.getInstance().setAcceptCookie(true);
        CookieManager.getInstance().setAcceptThirdPartyCookies(web, false);

        web.setWebViewClient(new Cliente());
        web.setWebChromeClient(new Chrome());
        // Anexos para baixar: o navegador do celular cuida do download.
        web.setDownloadListener((url, ua, disposicao, tipo, tamanho) -> abrirFora(Uri.parse(url)));
        // O site só mostra o botão "Entrar pelo navegador" quando encontra isto.
        web.addJavascriptInterface(new Ponte(), "ProsaAndroid");

        if (estado != null) {
            web.restoreState(estado);
        } else {
            web.loadUrl(enderecoInicial(getIntent()));
        }
        receberLogin(getIntent());
    }

    private String enderecoInicial(Intent intent) {
        Uri dados = intent != null ? intent.getData() : null;
        if (dados != null && HOST.equals(dados.getHost())) return dados.toString();
        return SITE;
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        Uri dados = intent.getData();
        if (dados != null && HOST.equals(dados.getHost())) web.loadUrl(dados.toString());
        receberLogin(intent);
    }

    // ---- Login pelo navegador -------------------------------------------------------------
    // O app abre /entrar-app no navegador com um desafio (SHA-256 de um segredo que fica só
    // aqui). A pessoa confirma lá, e o navegador volta com prosa://login?codigo=...&estado=...
    // O site troca o código por um login só se receber junto o segredo, que o app manda agora.

    private static final String PREFS_LOGIN = "login-navegador";
    private static final long VALIDADE_PEDIDO_MS = 10 * 60 * 1000;
    private static final java.util.regex.Pattern CODIGO_VALIDO =
            java.util.regex.Pattern.compile("^[A-Za-z0-9_.-]{20,2048}$");

    private String loginPendente; // JavaScript a rodar quando a página do Prosa terminar de abrir
    private boolean paginaPronta;

    private class Ponte {
        @android.webkit.JavascriptInterface
        public void entrarPeloNavegador() {
            runOnUiThread(MainActivity.this::abrirLoginNoNavegador);
        }
    }

    private static String aleatorio(int bytes) {
        byte[] b = new byte[bytes];
        new java.security.SecureRandom().nextBytes(b);
        return base64url(b);
    }

    private static String base64url(byte[] b) {
        return android.util.Base64.encodeToString(b,
                android.util.Base64.URL_SAFE | android.util.Base64.NO_PADDING | android.util.Base64.NO_WRAP);
    }

    private void abrirLoginNoNavegador() {
        String verificador = aleatorio(32);
        String estado = aleatorio(16);
        String desafio;
        try {
            byte[] soma = java.security.MessageDigest.getInstance("SHA-256")
                    .digest(verificador.getBytes(java.nio.charset.StandardCharsets.US_ASCII));
            desafio = base64url(soma);
        } catch (java.security.NoSuchAlgorithmException e) {
            return; // todo Android tem SHA-256
        }
        getSharedPreferences(PREFS_LOGIN, MODE_PRIVATE).edit()
                .putString("verificador", verificador)
                .putString("estado", estado)
                .putLong("quando", System.currentTimeMillis())
                .apply();

        Uri endereco = Uri.parse(SITE + "/entrar-app").buildUpon()
                .appendQueryParameter("desafio", desafio)
                .appendQueryParameter("estado", estado)
                .build();
        // Abre no navegador de verdade (onde a pessoa já está logada), não no próprio app,
        // que também atende os endereços do Prosa.
        Intent navegador = new Intent(Intent.ACTION_VIEW, endereco);
        navegador.addCategory(Intent.CATEGORY_BROWSABLE);
        navegador.setSelector(Intent.makeMainSelectorActivity(Intent.ACTION_MAIN, Intent.CATEGORY_APP_BROWSER));
        try {
            startActivity(navegador);
        } catch (ActivityNotFoundException e) {
            android.widget.Toast.makeText(this, "Nenhum navegador encontrado no celular.", android.widget.Toast.LENGTH_LONG).show();
        }
    }

    private void receberLogin(Intent intent) {
        Uri dados = intent != null ? intent.getData() : null;
        if (dados == null || !"prosa".equals(dados.getScheme()) || !"login".equals(dados.getHost())) return;
        intent.setData(null); // não repetir se a tela for recriada

        android.content.SharedPreferences prefs = getSharedPreferences(PREFS_LOGIN, MODE_PRIVATE);
        String verificador = prefs.getString("verificador", null);
        String estado = prefs.getString("estado", null);
        long quando = prefs.getLong("quando", 0);
        prefs.edit().clear().apply();

        String codigo = dados.getQueryParameter("codigo");
        boolean valido = verificador != null && estado != null
                && estado.equals(dados.getQueryParameter("estado"))
                && System.currentTimeMillis() - quando < VALIDADE_PEDIDO_MS
                && codigo != null && CODIGO_VALIDO.matcher(codigo).matches();
        if (!valido) {
            android.widget.Toast.makeText(this,
                    "Esse login não foi pedido por este app, ou demorou demais. Tente de novo.",
                    android.widget.Toast.LENGTH_LONG).show();
            return;
        }
        // codigo e verificador só têm letras, números, "-", "_" e "." (conferido acima).
        loginPendente = "window.__prosaEntrarApp && window.__prosaEntrarApp('" + codigo + "', '" + verificador + "')";
        if (paginaPronta) rodarLoginPendente();
    }

    private void rodarLoginPendente() {
        if (loginPendente == null) return;
        String js = loginPendente;
        loginPendente = null;
        web.evaluateJavascript(js, null);
    }

    @Override
    protected void onSaveInstanceState(Bundle estado) {
        super.onSaveInstanceState(estado);
        web.saveState(estado);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void onBackPressed() {
        if (web.canGoBack()) web.goBack();
        else super.onBackPressed();
    }

    @Override
    protected void onDestroy() {
        if (web != null) web.destroy();
        super.onDestroy();
    }

    private void abrirFora(Uri uri) {
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, uri));
        } catch (ActivityNotFoundException ignorado) {
            // nenhum app sabe abrir: fica onde está
        }
    }

    /** Navegação: o Prosa fica no app; qualquer outro endereço abre no navegador. */
    private class Cliente extends WebViewClient {
        @Override
        public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest req) {
            Uri uri = req.getUrl();
            String esquema = uri.getScheme();
            if (("https".equals(esquema) || "http".equals(esquema)) && HOST.equals(uri.getHost())) {
                return false;
            }
            abrirFora(uri);
            return true;
        }

        @Override
        public void onPageStarted(WebView view, String url, Bitmap icone) {
            view.setVisibility(View.VISIBLE);
            paginaPronta = false;
        }

        @Override
        public void onPageFinished(WebView view, String url) {
            Uri uri = Uri.parse(url);
            paginaPronta = "https".equals(uri.getScheme()) && HOST.equals(uri.getHost());
            if (paginaPronta) rodarLoginPendente();
        }

        @Override
        public void onReceivedError(WebView view, WebResourceRequest req, WebResourceError erro) {
            if (!req.isForMainFrame()) return;
            String html = "<!doctype html><html lang='pt-BR'><head><meta charset='utf-8'>"
                    + "<meta name='viewport' content='width=device-width,initial-scale=1'>"
                    + "<style>body{margin:0;height:100vh;display:grid;place-items:center;text-align:center;"
                    + "background:#0b0f2e;color:#e5eafb;font-family:sans-serif;padding:24px;box-sizing:border-box}"
                    + "button{margin-top:16px;padding:12px 24px;border:0;border-radius:8px;background:#5865f2;"
                    + "color:#fff;font-size:16px}</style></head><body><div>"
                    + "<p>Não deu para abrir o Prosa.<br>Confira sua internet e tente de novo.</p>"
                    + "<button onclick=\"location.href='" + SITE + "'\">Tentar de novo</button>"
                    + "</div></body></html>";
            view.loadDataWithBaseURL(SITE, html, "text/html", "utf-8", null);
        }
    }

    /** Permissões de microfone e câmera e o seletor de arquivos. */
    private class Chrome extends WebChromeClient {
        @Override
        public void onPermissionRequest(PermissionRequest req) {
            runOnUiThread(() -> pedirPermissoes(req));
        }

        @Override
        public void onPermissionRequestCanceled(PermissionRequest req) {
            if (req == permissaoPendente) permissaoPendente = null;
        }

        @Override
        public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback,
                                         FileChooserParams params) {
            if (arquivosPendentes != null) arquivosPendentes.onReceiveValue(null);
            arquivosPendentes = callback;
            Intent intent = params.createIntent();
            if (params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE) {
                intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true);
            }
            try {
                startActivityForResult(intent, PEDIDO_ARQUIVOS);
            } catch (ActivityNotFoundException e) {
                arquivosPendentes = null;
                return false;
            }
            return true;
        }
    }

    private void pedirPermissoes(PermissionRequest req) {
        // Só o próprio Prosa pode pedir microfone e câmera.
        if (req.getOrigin() == null || !HOST.equals(req.getOrigin().getHost())) {
            req.deny();
            return;
        }
        List<String> faltam = new ArrayList<>();
        for (String r : req.getResources()) {
            String p = permissaoAndroid(r);
            if (p != null && checkSelfPermission(p) != PackageManager.PERMISSION_GRANTED && !faltam.contains(p)) {
                faltam.add(p);
            }
        }
        if (faltam.isEmpty()) {
            concederPossiveis(req);
            return;
        }
        if (permissaoPendente != null) permissaoPendente.deny();
        permissaoPendente = req;
        requestPermissions(faltam.toArray(new String[0]), PEDIDO_PERMISSOES);
    }

    private static String permissaoAndroid(String recurso) {
        if (PermissionRequest.RESOURCE_AUDIO_CAPTURE.equals(recurso)) return Manifest.permission.RECORD_AUDIO;
        if (PermissionRequest.RESOURCE_VIDEO_CAPTURE.equals(recurso)) return Manifest.permission.CAMERA;
        return null;
    }

    /** Concede ao site só o que o Android liberou (ex.: microfone sim, câmera não). */
    private void concederPossiveis(PermissionRequest req) {
        List<String> ok = new ArrayList<>();
        for (String r : req.getResources()) {
            String p = permissaoAndroid(r);
            if (p != null && checkSelfPermission(p) == PackageManager.PERMISSION_GRANTED) ok.add(r);
        }
        if (ok.isEmpty()) req.deny();
        else req.grant(ok.toArray(new String[0]));
    }

    @Override
    public void onRequestPermissionsResult(int codigo, String[] permissoes, int[] resultados) {
        super.onRequestPermissionsResult(codigo, permissoes, resultados);
        if (codigo != PEDIDO_PERMISSOES || permissaoPendente == null) return;
        PermissionRequest req = permissaoPendente;
        permissaoPendente = null;
        concederPossiveis(req);
    }

    @Override
    protected void onActivityResult(int codigo, int resultado, Intent dados) {
        super.onActivityResult(codigo, resultado, dados);
        if (codigo != PEDIDO_ARQUIVOS || arquivosPendentes == null) return;
        Uri[] escolhidos = null;
        if (resultado == RESULT_OK && dados != null) {
            if (dados.getClipData() != null) {
                int n = dados.getClipData().getItemCount();
                escolhidos = new Uri[n];
                for (int i = 0; i < n; i++) escolhidos[i] = dados.getClipData().getItemAt(i).getUri();
            } else if (dados.getData() != null) {
                escolhidos = new Uri[]{dados.getData()};
            }
        }
        arquivosPendentes.onReceiveValue(escolhidos);
        arquivosPendentes = null;
    }
}
