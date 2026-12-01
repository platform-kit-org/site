// The tabs of the ways to install, and the choice of a version on the page of
// a component. Without this script, the page shows all tabs and all steps.
// The pattern of the tabs is the WAI-ARIA tabs pattern with automatic
// activation: the arrow keys, Home and End move between the tabs.
(function () {
  'use strict';

  function setupTabs(box) {
    var list = box.querySelector('[role="tablist"]');
    var tabs = Array.prototype.slice.call(box.querySelectorAll('[role="tab"]'));
    if (!list || tabs.length === 0) {
      return;
    }
    function select(tab, focus) {
      tabs.forEach(function (t) {
        var on = t === tab;
        t.setAttribute('aria-selected', on ? 'true' : 'false');
        t.tabIndex = on ? 0 : -1;
        var panel = document.getElementById(t.getAttribute('aria-controls'));
        if (panel) {
          panel.hidden = !on;
        }
      });
      if (focus) {
        tab.focus();
      }
    }
    list.hidden = false;
    box.classList.add('pk-tabs-js');
    select(tabs[0], false);
    tabs.forEach(function (tab, i) {
      tab.addEventListener('click', function () {
        select(tab, false);
      });
      tab.addEventListener('keydown', function (e) {
        var next = null;
        if (e.key === 'ArrowRight') {
          next = tabs[(i + 1) % tabs.length];
        } else if (e.key === 'ArrowLeft') {
          next = tabs[(i - 1 + tabs.length) % tabs.length];
        } else if (e.key === 'Home') {
          next = tabs[0];
        } else if (e.key === 'End') {
          next = tabs[tabs.length - 1];
        }
        if (next) {
          e.preventDefault();
          select(next, true);
        }
      });
    });
  }

  function setupUpgrade(box) {
    var choice = box.querySelector('.pk-upgrade-choice');
    var select = box.querySelector('select');
    var items = Array.prototype.slice.call(box.querySelectorAll('[data-index]'));
    if (!choice || !select) {
      return;
    }
    function show() {
      var have = Number(select.value);
      items.forEach(function (item) {
        item.hidden = Number(item.getAttribute('data-index')) <= have;
      });
    }
    choice.hidden = false;
    select.addEventListener('change', show);
    show();
  }

  document.querySelectorAll('[data-tabs]').forEach(setupTabs);
  document.querySelectorAll('[data-upgrade]').forEach(setupUpgrade);
})();
