package nas

// pluginShimTemplate 参数依次为 PREFIX、TOKEN、BRIDGE_URL。
// 注入位置在 </html> 之前（设备 js-bridge.js 之后），直接覆盖 window.hs_callHandler。
const pluginShimTemplate = `(function () {
  var PREFIX = %s;
  var TOKEN = %s;
  var BRIDGE_URL = %s;
  function log() {
    try { console.log.apply(console, ['[minas-bridge]'].concat([].slice.call(arguments))); } catch (e) {}
  }
  function rewriteURL(u) {
    try {
      var parsed = new URL(u, window.location.href);
      if (/^https?:$/.test(parsed.protocol) && parsed.origin !== window.location.origin &&
          /^\/(cgi-bin|plugin|mediacenter|image|static)(\/|$)/.test(parsed.pathname)) {
        var basePath = parsed.pathname;
        if (basePath.indexOf(PREFIX + '/') === 0) basePath = basePath.slice(PREFIX.length);
        return PREFIX + basePath + parsed.search + parsed.hash;
      }
      if (parsed.origin === window.location.origin &&
          /^\/(cgi-bin|plugin|mediacenter|image)(\/|$)/.test(parsed.pathname) &&
          parsed.pathname.indexOf(PREFIX + '/') !== 0) {
        return PREFIX + parsed.pathname + parsed.search + parsed.hash;
      }
    } catch (e) {}
    return u;
  }
  var xhrOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url) {
    var args = Array.prototype.slice.call(arguments);
    if (typeof url === 'string') args[1] = rewriteURL(url);
    return xhrOpen.apply(this, args);
  };
  if (window.fetch) {
    var origFetch = window.fetch;
    window.fetch = function (input, init) {
      try {
        if (typeof input === 'string') {
          input = rewriteURL(input);
        } else if (input && typeof input.url === 'string') {
          var rewritten = rewriteURL(input.url);
          if (rewritten !== input.url) input = rewritten;
        }
      } catch (e) {}
      return origFetch.call(this, input, init);
    };
  }
  function respond(cb, payload) {
    setTimeout(function () {
      try { if (typeof cb === 'function') cb(JSON.stringify(payload)); } catch (e) { log('callback error', e); }
    }, 0);
  }
  window.hs_callHandler = function (name, data, cb) {
    var params = (data && typeof data === 'object') ? data : {};
    fetch(BRIDGE_URL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ method: name, params: params })
    }).then(function (r) { return r.json(); }).then(function (payload) {
      respond(cb, payload);
    }).catch(function (err) {
      log('bridge request failed', name, err);
      respond(cb, { code: -1, cmd: params.cmd || name, msg: String(err) });
    });
  };
  log('shim ready');
})();
`
