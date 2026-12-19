// Cargador de la capa de particulas (fx3d.js + three.js, ~1 MB comprimido).
//
// window.avalanchaFx expone land/slam/shatter/confetti. La capa se importa
// al abrir la pagina (o con el primer efecto); hasta entonces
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

  // Puente entre paginas: si la anterior dejo una foto del remolino (ver
  // fx3d.js), se pone de fondo ya, antes de que el remolino arranque, para
  // que no se note el cambio de pagina.
  if (!off()) {
    try {
      var snap = JSON.parse(sessionStorage.getItem('av-swirl') || 'null');
      if (snap && snap.img && Date.now() - snap.t < 15000 && /^data:image\/jpeg;base64,[A-Za-z0-9+\/=]+$/.test(snap.img)) {
        var de = document.documentElement;
        de.style.backgroundImage = 'url("' + snap.img + '")';
        de.style.backgroundSize = '100% 100%';
        de.classList.add('swirl-resume');
      }
    } catch (err) {
      // sin foto: queda el degradado del tapete
    }
  }

  function load() {
    if (loading || failed) {
      return;
    }
    loading = true;
    import('/static/fx3d.js?v=6').then(function (m) {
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

  // Carga inmediata: el remolino es el fondo de todas las paginas y la capa
  // ya esta en cache tras la primera visita (~0.1 s en arrancar).
  if (!off()) {
    load();
  }
})();
