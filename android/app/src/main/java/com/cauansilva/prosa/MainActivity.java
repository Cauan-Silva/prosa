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

        if (estado != null) {
            web.restoreState(estado);
        } else {
            web.loadUrl(enderecoInicial(getIntent()));
        }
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
