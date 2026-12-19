// Cargador de la capa de particulas (fx3d.js + three.js, ~1 MB comprimido).
//
// window.avalanchaFx expone land/slam/shatter/confetti. La capa se importa
// poco despues de abrir la sala (o con el primer efecto); hasta entonces
// los efectos esperan en cola un instante y, si llegan tarde, se descartan
// (sus coordenadas ya no valdrian). Sin WebGPU three.js usa WebGL2; sin
// ninguno de los dos, o con movimiento reducido, no hace nada: las
// animaciones CSS de anim.js siguen igual.
(function () {
  var api = null;
  var queue = [];
  var loading = false;
  var failed = false;
  var mq = window.matchMedia ? window.matchMedia('(prefers-reduced-motion: reduce)') : null;

  function off() {
    return failed || document.hidden || !!(mq && mq.matches);
  }

  function load() {
    if (loading || failed) {
      return;
    }
    loading = true;
    import('/static/fx3d.js?v=4').then(function (m) {
      return m.start();
    }).then(function (a) {
      api = a;
      var now = Date.now();
      var q = queue.splice(0);
      for (var i = 0; i < q.length; i++) {
        if (now - q[i].at < 400) {
          api[q[i].name].apply(null, q[i].args);
        }
      }
    }, function () {
      failed = true;
      queue = [];
    });
  }

  function call(name, args) {
    if (off()) {
      return;
    }
    if (api) {
      api[name].apply(null, args);
      return;
    }
    queue.push({ name: name, args: args, at: Date.now() });
    load();
  }

  function method(name) {
    return function () { call(name, Array.prototype.slice.call(arguments)); };
  }

  window.avalanchaFx = {
    land: method('land'),
    slam: method('slam'),
    shatter: method('shatter'),
    confetti: method('confetti'),
    firework: method('firework'),
    heat: method('heat'),
    backend: function () { return api ? api.backend : (failed ? 'none' : 'loading'); }
  };

  // Precarga tranquila: que el primer efecto no espere a la descarga. En la
  // portada, antes: el remolino es el fondo.
  var home = document.body && document.body.classList.contains('page-home');
  setTimeout(function () {
    if (!off()) {
      load();
    }
  }, home ? 300 : 1500);
})();
