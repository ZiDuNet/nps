(function () {
    'use strict';

    // window.nps is defined by an inline script near the end of the layout,
    // after this file loads, so both values are read at call time.
    function base() {
        return (window.nps && window.nps.web_base_url) || '';
    }

    function suppressKey() {
        return 'nps-ann-suppress:' + ((window.nps && window.nps.announcementEpoch) || '');
    }
    var modalEl = null;
    var modal = null;
    var queue = [];
    var current = null;
    var ackPending = false;

    function english() {
        return typeof window.npsIsEnglish === 'function' && window.npsIsEnglish();
    }

    function pick(zh, en) {
        return english() && en ? en : (zh || en || '');
    }

    function suppressThisLogin() {
        try {
            window.sessionStorage.setItem(suppressKey(), '1');
        } catch (error) {
            // Storage can be blocked; the notice simply appears again.
        }
    }

    function suppressed() {
        try {
            return window.sessionStorage.getItem(suppressKey()) === '1';
        } catch (error) {
            return false;
        }
    }

    function items() {
        var holder = document.getElementById('nps-announcement-source');
        if (!holder) return [];
        return Array.prototype.slice.call(holder.querySelectorAll('[data-announcement-id]')).map(function (node) {
            return {
                id: node.getAttribute('data-announcement-id'),
                mode: node.getAttribute('data-mode') || 'modal',
                level: node.getAttribute('data-level') || 'info',
                titleZH: node.getAttribute('data-title-zh') || '',
                titleEN: node.getAttribute('data-title-en') || '',
                bodyZH: (node.querySelector('[data-body-zh]') || {}).innerHTML || '',
                bodyEN: (node.querySelector('[data-body-en]') || {}).innerHTML || ''
            };
        });
    }

    function levelLabel(level) {
        var labels = {
            info: [ '通知', 'Notice' ],
            warning: [ '重要', 'Important' ],
            maintenance: [ '维护', 'Maintenance' ]
        };
        var pair = labels[level] || labels.info;
        return english() ? pair[1] : pair[0];
    }

    function syncLanguage() {
        var zh = document.querySelectorAll('.nps-ann-zh');
        var en = document.querySelectorAll('.nps-ann-en');
        var showEN = english();
        Array.prototype.forEach.call(zh, function (node) { node.hidden = showEN; });
        Array.prototype.forEach.call(en, function (node) { node.hidden = !showEN; });
    }

    function render(item) {
        if (!item || !modalEl) return;
        var badge = modalEl.querySelector('[data-ann-level]');
        var title = modalEl.querySelector('[data-ann-title]');
        var bodyZH = modalEl.querySelector('[data-ann-body-zh]');
        var bodyEN = modalEl.querySelector('[data-ann-body-en]');
        badge.textContent = levelLabel(item.level);
        badge.className = 'nps-ann-level nps-ann-level-' + (item.level || 'info');
        title.textContent = pick(item.titleZH, item.titleEN);
        title.setAttribute('data-i18n-zh', item.titleZH || item.titleEN || '');
        title.setAttribute('data-i18n-en', item.titleEN || item.titleZH || '');
        bodyZH.innerHTML = item.bodyZH || '';
        bodyEN.innerHTML = item.bodyEN || '';
        syncLanguage();
    }

    function show(item) {
        if (!modal || !item) return;
        current = item;
        render(item);
        modal.show();
    }

    function showNext() {
        current = queue.shift() || null;
        if (current) {
            show(current);
        } else if (modal && modalEl.classList.contains('show')) {
            modal.hide();
        }
    }

    function removeDashboardCard(id) {
        var cards = document.querySelectorAll('[data-announcement-card="' + id + '"]');
        Array.prototype.forEach.call(cards, function (card) {
            if (card.parentNode) card.parentNode.removeChild(card);
        });
    }

    function ack(item) {
        if (!item || ackPending) return;
        ackPending = true;
        var button = modalEl ? modalEl.querySelector('[data-ann-ack]') : null;
        if (button) button.disabled = true;
        jQuery.post(base() + '/announcement/ack', { id: item.id }, function (response) {
            if (!response || !response.status) {
                if (typeof npsNotify === 'function') {
                    npsNotify('error', (response && response.msg) || pick('标记失败，请重试', 'Could not record the acknowledgement'));
                }
                return;
            }
            removeDashboardCard(item.id);
            if (current && current.id === item.id) {
                current = null;
                showNext();
            }
        }).fail(function (xhr) {
            if (typeof npsNotify === 'function') {
                var data = xhr.responseJSON || {};
                npsNotify('error', data.msg || pick('标记失败，请重试', 'Could not record the acknowledgement'));
            }
        }).always(function () {
            ackPending = false;
            if (button) button.disabled = false;
        });
    }

    function bind() {
        modalEl = document.getElementById('nps-announcement-modal');
        if (!modalEl || !window.bootstrap || !window.bootstrap.Modal) return;
        modal = new window.bootstrap.Modal(modalEl);

        var close = modalEl.querySelector('[data-ann-close]');
        if (close) close.addEventListener('click', function () {
            // Closing is not an acknowledgement: the notice returns on the
            // next sign-in, and the dashboard card stays in place.
            suppressThisLogin();
            current = null;
            queue = [];
            modal.hide();
        });
        var ackButton = modalEl.querySelector('[data-ann-ack]');
        if (ackButton) ackButton.addEventListener('click', function () {
            ack(current);
        });
        modalEl.addEventListener('hidden.bs.modal', function () {
            if (!suppressed() && current) suppressThisLogin();
        });
        document.addEventListener('click', function (event) {
            var opener = event.target.closest ? event.target.closest('[data-announcement-open]') : null;
            if (!opener) return;
            event.preventDefault();
            var id = opener.getAttribute('data-announcement-open');
            var all = items();
            for (var i = 0; i < all.length; i++) {
                if (all[i].id === id) { show(all[i]); return; }
            }
        });
        var languageMenu = document.getElementById('languagemenu');
        if (languageMenu && languageMenu.nextElementSibling) {
            languageMenu.nextElementSibling.addEventListener('click', function () {
                window.setTimeout(syncLanguage, 60);
            });
        }
        // Console navigation swaps page content without reloading the shell,
        // so new announcement cards need the language state applied again.
        if (window.MutationObserver) {
            var pendingSync = null;
            new window.MutationObserver(function () {
                if (pendingSync) return;
                pendingSync = window.setTimeout(function () {
                    pendingSync = null;
                    syncLanguage();
                }, 40);
            }).observe(document.body, { childList: true, subtree: true });
        }
        syncLanguage();
    }

    window.npsAnnouncement = {
        ack: function (id) {
            var all = items();
            for (var i = 0; i < all.length; i++) {
                if (all[i].id === String(id)) {
                    ack(all[i]);
                    return;
                }
            }
        },
        syncLanguage: syncLanguage
    };

    function boot() {
        bind();
        if (suppressed()) return;
        queue = items().filter(function (item) { return item.mode === 'modal'; });
        if (queue.length && modal) {
            showNext();
        }
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', boot);
    } else {
        boot();
    }
}());
