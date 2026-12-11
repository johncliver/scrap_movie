export default {
  async fetch(request) {
    const { searchParams } = new URL(request.url);
    const targetUrl = searchParams.get('url');

    if (!targetUrl || !targetUrl.startsWith('https://embed69.org')) {
      return new Response('Falta la URL de destino o no es válida.', { status: 400 });
    }

    // Headers limpios hacia embed69.org (no reenviar Host ni cabeceras CF-* del cliente)
    const upstreamHeaders = new Headers({
      'Referer': 'https://sololatino.net/',
      'Origin': 'https://sololatino.net',
      'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
      'Accept': 'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
      'Accept-Language': 'es-ES,es;q=0.9,en;q=0.8',
    });

    const response = await fetch(targetUrl, {
      method: 'GET',
      headers: upstreamHeaders,
      redirect: 'follow',
    });

    const newHeaders = new Headers(response.headers);
    newHeaders.set('Access-Control-Allow-Origin', '*');
    newHeaders.delete('X-Frame-Options');
    newHeaders.delete('Content-Security-Policy');
    newHeaders.delete('Content-Security-Policy-Report-Only');
    newHeaders.delete('Content-Encoding');
    newHeaders.delete('Content-Length');
    // Evita que los iframes hijos (morencius.com, etc.) reciban el dominio del Worker como Referer
    newHeaders.set('Referrer-Policy', 'no-referrer');

    const contentType = response.headers.get('Content-Type') || '';
    if (contentType.includes('text/html')) {
      let html = await response.text();

      // Inyectar <base> y meta no-referrer al inicio de <head>
      const injection = `<base href="https://embed69.org/"><meta name="referrer" content="no-referrer">`;
      if (/<head[^>]*>/i.test(html)) {
        html = html.replace(/<head[^>]*>/i, match => `${match}${injection}`);
      } else {
        html = injection + html;
      }

      // Asegurar que cualquier <iframe ...> creado tenga referrerpolicy="no-referrer"
      html = html.replace(/<iframe\b([^>]*)>/gi, (match, attrs) => {
        if (/referrerpolicy=/i.test(attrs)) return match;
        return `<iframe referrerpolicy="no-referrer"${attrs}>`;
      });

      return new Response(html, {
        status: response.status,
        statusText: response.statusText,
        headers: newHeaders,
      });
    }

    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers: newHeaders,
    });
  },
};
