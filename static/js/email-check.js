// Live e-mail validation with "Did you mean ...?" suggestions.
// Add data-email-check="single" (one address) or data-email-check="list" (comma/semicolon separated)
// to an <input>. Works without jQuery. Keep the typo lists in sync with lib/email.go.
(function () {
  'use strict';
  var EMAIL_RE = /^[A-Za-z0-9._%+'-]+@[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?)+$/;
  var TYPO_DOMAINS = {
    'gmial.com': 'gmail.com', 'gmai.com': 'gmail.com', 'gamil.com': 'gmail.com', 'gmail.co': 'gmail.com',
    'gmil.com': 'gmail.com', 'gnail.com': 'gmail.com', 'gmaill.com': 'gmail.com',
    'hotmial.com': 'hotmail.com', 'hotmal.com': 'hotmail.com', 'hotmai.com': 'hotmail.com',
    'outlok.com': 'outlook.com', 'outllook.com': 'outlook.com', 'outlool.com': 'outlook.com',
    'yaho.com': 'yahoo.com', 'yahho.com': 'yahoo.com', 'yahooo.com': 'yahoo.com', 'yhoo.com': 'yahoo.com',
    'iclod.com': 'icloud.com', 'icloud.co': 'icloud.com'
  };
  var TLD_FIXES = { con: 'com', cmo: 'com', ocm: 'com', coom: 'com', comm: 'com', vom: 'com', xom: 'com',
                    met: 'net', nte: 'net', ogr: 'org' };
  var KNOWN = ['gmail.com', 'yahoo.com', 'outlook.com', 'hotmail.com', 'icloud.com'];

  function isValid(s) { return s.length <= 254 && EMAIL_RE.test(s); }

  function suggest(s) {
    var orig = s.trim();
    var t = orig.replace(/\s+/g, '').replace(/[.,;]+$/, '');
    while (t.indexOf('@@') !== -1) { t = t.replace('@@', '@'); }
    if (t.indexOf('@') === -1) {
      var low = t.toLowerCase();
      for (var i = 0; i < KNOWN.length; i++) {
        var d = KNOWN[i];
        if (low.length > d.length && low.slice(-d.length) === d) { t = t.slice(0, -d.length) + '@' + d; break; }
      }
    }
    var at = t.lastIndexOf('@');
    if (at > 0) {
      var local = t.slice(0, at), domain = t.slice(at + 1).toLowerCase();
      while (domain.indexOf('..') !== -1) { domain = domain.replace('..', '.'); }
      if (TYPO_DOMAINS[domain]) {
        domain = TYPO_DOMAINS[domain];
      } else {
        var dot = domain.lastIndexOf('.');
        if (dot > 0 && TLD_FIXES[domain.slice(dot + 1)]) { domain = domain.slice(0, dot + 1) + TLD_FIXES[domain.slice(dot + 1)]; }
      }
      t = local + '@' + domain;
    }
    return (t !== orig && isValid(t)) ? t : '';
  }

  function setup(input) {
    var mode = input.getAttribute('data-email-check');
    var hint = document.createElement('div');
    hint.className = 'text-danger small mb-2';
    hint.setAttribute('aria-live', 'polite');
    var anchor = input.closest('.input-group') || input;
    anchor.parentNode.insertBefore(hint, anchor.nextSibling);
    var touched = false;

    function run() {
      var raw = input.value;
      var parts = mode === 'list' ? raw.split(/[;,\n]+/) : [raw];
      var problems = [];
      parts.forEach(function (p) {
        var v = p.trim();
        if (!v) { return; }
        if (isValid(v)) {
          // valid syntax, but it may still be a typo of a well-known domain (gmial.com, .con ...): soft warning only
          var guess = suggest(v);
          if (guess) { problems.push({ bad: v, fix: guess, soft: true }); }
          return;
        }
        var fix = suggest(v);
        if (!fix && mode === 'list') {
          // several addresses separated only by spaces: suggest commas
          var pieces = v.split(/\s+/);
          if (pieces.length > 1 && pieces.every(isValid)) { fix = pieces.join(', '); }
        }
        problems.push({ bad: v, fix: fix });
      });

      while (hint.firstChild) { hint.removeChild(hint.firstChild); }
      var hard = problems.some(function (pr) { return !pr.soft; });
      input.setCustomValidity(hard ? 'Please correct the e-mail address.' : '');
      problems.forEach(function (pr) {
        var line = document.createElement('div');
        if (pr.soft) { line.className = 'text-warning'; }
        line.appendChild(document.createTextNode(pr.soft ? '"' + pr.bad + '" may contain a typo.' : '"' + pr.bad + '" is not a valid e-mail address.'));
        if (pr.fix) {
          line.appendChild(document.createTextNode(' Did you mean '));
          var a = document.createElement('a');
          a.href = '#';
          a.textContent = pr.fix;
          a.addEventListener('click', function (e) {
            e.preventDefault();
            input.value = input.value.replace(pr.bad, pr.fix);
            run();
            input.focus();
          });
          line.appendChild(a);
          line.appendChild(document.createTextNode('?'));
        }
        hint.appendChild(line);
      });
    }

    input.addEventListener('blur', function () { touched = true; run(); });
    input.addEventListener('input', function () { if (touched || hint.firstChild) { run(); } });
    if (input.value) { touched = true; run(); }
  }

  document.addEventListener('DOMContentLoaded', function () {
    var inputs = document.querySelectorAll('input[data-email-check]');
    for (var i = 0; i < inputs.length; i++) { setup(inputs[i]); }
  });
})();
