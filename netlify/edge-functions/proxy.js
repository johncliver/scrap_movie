// netlify/edge-functions/proxy.js

export default async (request, context) => {
  const url = new URL(request.url);

  // Solo actuamos en las rutas que empiezan por /e/
  if (!url.pathname.startsWith('/e/')) {
    return; // Deja que Netlify sirva el archivo estático normalmente
  }

  // 1. Construir la URL de destino en embed69.org
  //    /e/f/tt33764258  ->  https://embed69.org/f/tt33764258
  const targetPath = url.pathname.replace(/^\/e/, '');
  const targetUrl = new URL(targetPath + url.search, 'https://embed69.org');

  // 2. Preparar la petición al servicio externo
  const proxyRequest = new Request(targetUrl.toString(), {
    method: request.method,
    headers: request.headers,
    redirect: 'manual', // Importante para manejar las redirecciones de embed69
  });

  // 3. AÑADIR LAS CABECERÍAS QUE NETLIFY IGNORA
  //    Estos son los headers que tu servidor Go sí aplicaba.
  proxyRequest.headers.set('Referer', 'https://sololatino.net/');
  proxyRequest.headers.set('Origin', 'https://sololatino.net');
  // Un User-Agent de navegador real para evitar bloqueos
  proxyRequest.headers.set('User-Agent', 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36');

  // 4. Realizar la petición y obtener la respuesta
  const response = await fetch(proxyRequest);

  // 5. Devolver la respuesta al navegador, copiando las cabeceras útiles.
  //    Es crucial NO copiar cabeceras que puedan romper el iframe
  //    (como X-Frame-Options o Content-Security-Policy).
  const newHeaders = new Headers();
  const headersToSkip = ['content-security-policy', 'x-frame-options', 'content-length'];

  for (const [key, value] of response.headers.entries()) {
    if (!headersToSkip.includes(key.toLowerCase())) {
      newHeaders.set(key, value);
    }
  }
  // Permitir que el iframe se muestre en tu dominio
  newHeaders.set('Access-Control-Allow-Origin', '*');

  return new Response(response.body, {
    status: response.status,
    statusText: response.statusText,
    headers: newHeaders,
  });
};