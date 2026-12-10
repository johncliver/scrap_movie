export default {
  async fetch(request) {
    const { searchParams } = new URL(request.url);
    const targetUrl = searchParams.get('url');

    // Validación básica: solo permitimos embed69.org
    if (!targetUrl || !targetUrl.startsWith('https://embed69.org')) {
      return new Response('Falta la URL de destino o no es válida.', { status: 400 });
    }

    const headers = new Headers(request.headers);
    headers.set('Referer', 'https://sololatino.net/');
    headers.set('Origin', 'https://sololatino.net');
    headers.set('User-Agent', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36');
    headers.set('Accept', 'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8');
    headers.set('Accept-Language', 'es-ES,es;q=0.9,en;q=0.8');

    const response = await fetch(targetUrl, {
      method: request.method,
      headers: headers,
      redirect: 'follow',
    });

    const newHeaders = new Headers(response.headers);
    newHeaders.set('Access-Control-Allow-Origin', '*');
    // Eliminamos cabeceras que impiden mostrar el embed en un iframe
    newHeaders.delete('X-Frame-Options');
    newHeaders.delete('Content-Security-Policy');
    newHeaders.delete('Content-Security-Policy-Report-Only');
    newHeaders.delete('Content-Encoding');

    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers: newHeaders,
    });
  },
};