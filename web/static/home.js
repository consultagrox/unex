// Portada: el nombre unico va en los dos formularios (hx-include), el codigo
// se pinta como cartas y el resumen de ajustes sigue a los campos. Se carga
// en todas las paginas: la portada puede llegar sin recargar (volver desde
// la sala), y entonces se prepara al asentarse #app.
(function () {

  // Nombre obligatorio: esta fuera de los formularios, asi que htmx no lo
  // valida. En captura, antes de que el submit llegue a htmx.
  document.addEventListener('submit', function (ev) {
    var form = ev.target;
    var name = document.getElementById('home-name');
    if (!name || !form.closest || !form.closest('.door')) {
      return;
    }
    if (!name.value.trim()) {
      name.value = '';
      ev.preventDefault();
      ev.stopPropagation();
      name.focus();
      name.reportValidity();
    }
  }, true);

  function init() {
    // Codigo en cartas: una boca arriba por caracter, dorsos para el resto.
    var field = document.querySelector('.code-field');
    if (!field || field.hasAttribute('data-ready')) {
      return; // no es la portada, o ya preparada
    }
    field.setAttribute('data-ready', '');
    var input = field && field.querySelector('.code-input');
    var cards = field && field.querySelector('.code-cards');
    function paint() {
      var v = input.value.toUpperCase();
      var n = Math.max(5, v.length);
      var html = '';
      for (var i = 0; i < n; i++) {
        var ch = v.charAt(i);
        var cls = 'cc' + (ch ? ' is-up' : '') + (i === v.length ? ' is-next' : '');
        html += '<span class="' + cls + '">' + (ch ? '<b>' + ch.replace(/[^A-Z0-9]/g, '') + '</b>' : '') + '</span>';
      }
      cards.innerHTML = html;
    }
    if (input && cards) {
      field.classList.add('is-cards');
      input.addEventListener('input', paint);
      paint();
    }

    // Resumen Modo / Partida / Turno / Precoz.
    var create = document.querySelector('.door-create form');
    function checkedText(sel) {
      var el = create.querySelector(sel + ':checked');
      if (!el) {
        return null;
      }
      var face = el.parentNode.querySelector('.mode-name, .chip-face');
      return face ? face.textContent.trim() : null;
    }
    function sum() {
      var set = function (key, text) {
        var dd = create.querySelector('[data-sum="' + key + '"]');
        if (dd && text !== null) {
          dd.textContent = text;
        }
        return dd;
      };
      var mode = set('mode', checkedText('input[name="mode"]'));
      var ext = create.querySelector('input[name="mode"][value="no_mercy"]');
      if (mode) {
        mode.classList.toggle('is-extreme', !!(ext && ext.checked));
      }
      set('timer', checkedText('input[name="timer"]'));
      set('turn', checkedText('input[name="turn"]'));
      var pen = create.querySelector('input[name="penalty"]');
      set('penalty', pen ? (pen.checked ? '+2' : 'No') : null);
    }
    if (create) {
      create.addEventListener('change', sum);
      sum();
      // Pasar por Crear sala calienta un poco el remolino.
      var go = create.querySelector('.btn-door-create');
      if (go) {
        go.addEventListener('pointerenter', function () {
          if (window.avalanchaFx) {
            window.avalanchaFx.heat(0.35);
          }
        });
      }
    }
  }

  init();
  document.addEventListener('htmx:afterSettle', function (ev) {
    if (ev.target && ev.target.id === 'app') {
      init();
    }
  });
  document.addEventListener('htmx:historyRestore', init);
})();
