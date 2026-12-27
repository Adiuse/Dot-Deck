'use strict';
// Network-only, never cache conversation data, assets, credentials, or responses.
self.addEventListener('install',()=>self.skipWaiting());
self.addEventListener('activate',event=>event.waitUntil(self.clients.claim()));
self.addEventListener('fetch',event=>{if(event.request.mode==='navigate'&&new URL(event.request.url).origin===self.location.origin){event.respondWith(fetch(event.request).catch(()=>new Response('Dot Deck is offline. Reconnect to the private Tailscale network and reload.\nدات دک آفلاین است. به شبکه خصوصی Tailscale متصل شو و صفحه را بازخوانی کن.\nDot Deck 当前离线。请重新连接私有 Tailscale 网络并刷新。',{status:503,headers:{'Content-Type':'text/plain; charset=utf-8','Cache-Control':'no-store'}})))}});
