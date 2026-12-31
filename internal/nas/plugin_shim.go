package nas

// pluginShimTemplate 参数依次为 PREFIX、TOKEN、BRIDGE_URL、IS_PLUGIN、PLUGIN_KIND、WEBDAV_PORT。
// 注入位置在 </html> 之前（设备 js-bridge.js 之后），直接覆盖 window.hs_callHandler。
// 影视墙保持纯 hs_callHandler 模式（不设置 window.microApp，避免页面切到未验证的 micro-app 分支）；
// 迅雷/百度网盘插件页额外提供 microApp 数据通道与 postMessage 桥接兼容，回包经 window.__minasPush 异步回传。
const pluginShimTemplate = `(function () {
  var PREFIX = %s;
  var TOKEN = %s;
  var BRIDGE_URL = %s;
  var IS_PLUGIN = %t;
  var PLUGIN_KIND = %s;
  var WEBDAV_PORT = %s;
  function log() {
    try { console.log.apply(console, ['[minas-bridge]'].concat([].slice.call(arguments))); } catch (e) {}
  }
  function rewriteURL(u) {
    try {
      var parsed = new URL(u, window.location.href);
      if (!/^https?:$/.test(parsed.protocol)) return u;
      // 页面预播放 WebDAV 校验拼 https://<window.location.hostname>:<webdavPort>/<cleanPath>，
      // 内嵌到本地 http 代理后 hostname 变成 127.0.0.1（本机），这里按 WebDAV 端口识别并改写到本地代理的只读 WebDAV 通道。
      if (parsed.origin !== window.location.origin &&
          (parsed.port === WEBDAV_PORT || parsed.port === '5000')) {
        return PREFIX + '/__webdav' + parsed.pathname + parsed.search;
      }
      if (parsed.origin !== window.location.origin &&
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

  window.__minasMicroListeners = [];
  window.__minasPush = function (payload) {
    var list = window.__minasMicroListeners.slice();
    if (list.length > 0) {
      setTimeout(function () {
        for (var i = 0; i < list.length; i++) {
          try { list[i](payload); } catch (e) { log('micro listener error', e); }
        }
      }, 0);
    } else {
      var tagged = {};
      try {
        for (var k in payload) if (Object.prototype.hasOwnProperty.call(payload, k)) tagged[k] = payload[k];
      } catch (e) {}
      tagged.__minasHost = 1;
      setTimeout(function () {
        try { window.dispatchEvent(new MessageEvent('message', { data: tagged })); } catch (e) {}
      }, 0);
    }
  };

  function postBridge(method, params, channel) {
    return fetch(BRIDGE_URL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ method: method, params: params, channel: channel })
    }).then(function (r) { return r.json(); });
  }

  window.hs_callHandler = function (name, data, cb) {
    var params = (data && typeof data === 'object') ? data : {};
    postBridge(name, params, 'hs').then(function (payload) {
      respond(cb, payload);
    }).catch(function (err) {
      log('bridge request failed', name, err);
      respond(cb, { code: -1, cmd: params.cmd || name, msg: String(err) });
    });
  };

  if (IS_PLUGIN) {
    function bridgeFromEnvelope(msg, channel) {
      if (!msg || typeof msg !== 'object') return;
      var inner = (msg.params && typeof msg.params === 'object') ? Object.assign({}, msg.params) : Object.assign({}, msg);
      if (msg.cmd && !inner.cmd) inner.cmd = msg.cmd;
      var method = inner.cmd || msg.cmd || msg.method || '';
      postBridge(method, inner, channel).then(function (payload) {
        if (payload && payload.code === -1 && payload.msg) {
          log('host bridge returned error', method, payload.msg);
          return;
        }
        if (payload && payload.silent === true) return;
        window.__minasPush(payload);
      }).catch(function (err) {
        log('plugin bridge failed', method, err);
      });
    }

    if (!window.microApp) {
      window.microApp = {
        dispatch: function (msg) { bridgeFromEnvelope(msg, 'micro'); },
        addDataListener: function (cb) {
          if (typeof cb === 'function') window.__minasMicroListeners.push(cb);
          return function () {
            var i = window.__minasMicroListeners.indexOf(cb);
            if (i >= 0) window.__minasMicroListeners.splice(i, 1);
          };
        },
        removeDataListener: function (cb) {
          var i = window.__minasMicroListeners.indexOf(cb);
          if (i >= 0) window.__minasMicroListeners.splice(i, 1);
        },
        clearDataListener: function () { window.__minasMicroListeners = []; },
        getGlobalData: function () { return {}; },
        setGlobalData: function () {},
        getData: function () { return {}; },
        setData: function () {}
      };
    }

    var outgoingCmds = {
      getPcInfo: 1, getWebDavInfo: 1, getDeviceInfo: 1, getUserInfo: 1, openTaskList: 1,
      download: 1, getDeviceStatus: 1, unbind: 1, openvideo: 1, openMediaDir: 1,
      xunleiAuthorize: 1, openBaiduOauth: 1, baiduAuthorize: 1
    };
    window.addEventListener('message', function (ev) {
      var d = ev.data;
      if (!d || typeof d !== 'object' || d.__minasHost) return;
      var innerCmd = (d.params && typeof d.params === 'object') ? d.params.cmd : null;
      var c = innerCmd || d.cmd;
      if (typeof c === 'string' && outgoingCmds[c]) {
        bridgeFromEnvelope(d, 'message');
      }
    });
  }
  log('shim ready', IS_PLUGIN ? ('plugin=' + PLUGIN_KIND) : 'wall');
})();
`
