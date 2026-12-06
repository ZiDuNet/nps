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

    var panelEl = null;
    var panelToggle = null;
    var panelOpen = false;
    var inbox = [];

    function english() {
        return typeof window.npsIsEnglish === 'function' && window.npsIsEnglish();
    }

    function pick(zh, en) {
        return english() && en ? en : (zh || en || '');
    }

    function notifyError(message) {
        if (typeof npsNotify === 'function') npsNotify('error', message);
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

    /* ---------------------------------------------------------------- notices
     * The login pop-up queue is driven by the server-rendered source (unread
     * modal notices only). The message-center list has its own source so
     * acknowledged notices can stay visible as history.
     */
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

    function loadInbox() {
        var holder = document.getElementById('nps-inbox-source');
        if (!holder) { inbox = []; return; }
        inbox = Array.prototype.slice.call(holder.querySelectorAll('[data-inbox-id]')).map(function (node) {
            return {
                id: node.getAttribute('data-inbox-id'),
                level: node.getAttribute('data-inbox-level') || 'info',
                pinned: node.getAttribute('data-inbox-pinned') === 'true',
                acked: node.getAttribute('data-inbox-acked') === 'true',
                createdAt: node.getAttribute('data-inbox-created') || '',
                startAt: node.getAttribute('data-inbox-start') || '',
                titleZH: node.getAttribute('data-inbox-title-zh') || '',
                titleEN: node.getAttribute('data-inbox-title-en') || ''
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

    /* ------------------------------------------------------------ notice modal */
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
        syncAckButton();
        syncLanguage();
    }

    function syncAckButton() {
        var button = modalEl ? modalEl.querySelector('[data-ann-ack]') : null;
        if (!button) return;
        button.hidden = !!(current && current.acked);
    }

    function show(item, fromQueue) {
        if (!modal || !item) return;
        item.fromQueue = !!fromQueue;
        current = item;
        render(item);
        modal.show();
    }

    function showNext() {
        current = queue.shift() || null;
        if (current) {
            show(current, true);
        } else if (modal && modalEl.classList.contains('show')) {
            modal.hide();
        }
    }

    /* --------------------------------------------------------- message center */
    function unreadCount() {
        return inbox.reduce(function (total, item) { return total + (item.acked ? 0 : 1); }, 0);
    }

    function updateBadge() {
        var badge = document.getElementById('nps-inbox-badge');
        var count = unreadCount();
        if (badge) {
            badge.textContent = count > 99 ? '99+' : String(count);
            badge.hidden = count <= 0;
        }
        if (panelToggle) panelToggle.classList.toggle('has-unread', count > 0);
        var head = document.getElementById('nps-inbox-unread');
        if (head) head.textContent = String(count);
        var total = document.getElementById('nps-inbox-total');
        if (total) total.textContent = String(inbox.length);
        if (window.nps) window.nps.announcementUnread = count;
    }

    function shortTime(raw) {
        var match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})/.exec(raw || '');
        if (!match) return '';
        return match[2] + '-' + match[3] + ' ' + match[4] + ':' + match[5];
    }

    function buildRow(item) {
        var row = document.createElement('button');
        row.type = 'button';
        row.className = 'nps-inbox-row ' + (item.acked ? 'is-read' : 'is-unread');
        row.setAttribute('data-inbox-open', item.id);

        var dot = document.createElement('span');
        dot.className = 'nps-inbox-dot';
        dot.setAttribute('aria-hidden', 'true');
        row.appendChild(dot);

        var main = document.createElement('span');
        main.className = 'nps-inbox-main';

        var title = document.createElement('span');
        title.className = 'nps-inbox-title';
        title.textContent = pick(item.titleZH, item.titleEN);
        main.appendChild(title);

        var meta = document.createElement('span');
        meta.className = 'nps-inbox-meta';
        var level = document.createElement('span');
        level.className = 'nps-ann-level nps-ann-level-' + (item.level || 'info');
        level.textContent = levelLabel(item.level);
        meta.appendChild(level);
        if (item.pinned) {
            var pin = document.createElement('i');
            pin.className = 'fa fa-thumb-tack';
            pin.title = pick('置顶', 'Pinned');
            pin.setAttribute('aria-label', pin.title);
            meta.appendChild(pin);
        }
        var time = shortTime(item.createdAt);
        if (time) {
            var stamp = document.createElement('span');
            stamp.textContent = time;
            meta.appendChild(stamp);
        }
        main.appendChild(meta);
        row.appendChild(main);
        return row;
    }

    function fillList(targetId, list, emptyId) {
        var target = document.getElementById(targetId);
        var empty = document.getElementById(emptyId);
        if (!target) return;
        target.textContent = '';
        list.forEach(function (item) { target.appendChild(buildRow(item)); });
        if (empty) empty.classList.toggle('is-visible', list.length === 0);
    }

    function renderPanel() {
        var unread = inbox.filter(function (item) { return !item.acked; });
        var history = inbox.filter(function (item) { return item.acked; });
        fillList('nps-inbox-unread-list', unread, 'nps-inbox-empty-unread');
        fillList('nps-inbox-history-list', history, 'nps-inbox-empty-history');
        updateBadge();
    }

    function setPanel(open) {
        if (!panelEl || !panelToggle) return;
        panelOpen = !!open;
        panelEl.hidden = !panelOpen;
        panelToggle.setAttribute('aria-expanded', panelOpen ? 'true' : 'false');
        if (panelOpen) renderPanel();
    }

    function openNotice(id) {
        jQuery.post(base() + '/announcement/view', { id: id }, function (response) {
            if (!response || !response.status || !response.data) {
                notifyError((response && response.msg) || pick('无法读取公告', 'Could not load the notice'));
                return;
            }
            var data = response.data;
            setPanel(false);
            show({
                id: String(data.id),
                level: data.level || 'info',
                mode: data.mode || 'modal',
                titleZH: data.title_zh || '',
                titleEN: data.title_en || '',
                bodyZH: data.body_zh || '',
                bodyEN: data.body_en || '',
                acked: !!data.acked
            }, false);
        }).fail(function (xhr) {
            var data = (xhr && xhr.responseJSON) || {};
            notifyError(data.msg || pick('无法读取公告', 'Could not load the notice'));
        });
    }

    function markAcked(id) {
        var changed = false;
        for (var i = 0; i < inbox.length; i++) {
            if (inbox[i].id === String(id) && !inbox[i].acked) {
                inbox[i].acked = true;
                changed = true;
            }
        }
        if (changed) renderPanel();
        var source = document.querySelectorAll('#nps-announcement-source [data-announcement-id="' + id + '"]');
        Array.prototype.forEach.call(source, function (node) {
            if (node.parentNode) node.parentNode.removeChild(node);
        });
    }

    function ack(item) {
        if (!item || ackPending) return;
        ackPending = true;
        var button = modalEl ? modalEl.querySelector('[data-ann-ack]') : null;
        if (button) button.disabled = true;
        jQuery.post(base() + '/announcement/ack', { id: item.id }, function (response) {
            if (!response || !response.status) {
                notifyError((response && response.msg) || pick('标记失败，请重试', 'Could not record the acknowledgement'));
                return;
            }
            markAcked(item.id);
            if (current && current.id === String(item.id)) {
                current.acked = true;
                if (current.fromQueue) {
                    current = null;
                    showNext();
                } else {
                    syncAckButton();
                }
            }
        }).fail(function (xhr) {
            var data = (xhr && xhr.responseJSON) || {};
            notifyError(data.msg || pick('标记失败，请重试', 'Could not record the acknowledgement'));
        }).always(function () {
            ackPending = false;
            if (button) button.disabled = false;
        });
    }

    function bind() {
        modalEl = document.getElementById('nps-announcement-modal');
        if (!modalEl || !window.bootstrap || !window.bootstrap.Modal) return;
        modal = new window.bootstrap.Modal(modalEl);

        // Both the header × and the footer button carry data-ann-close; bind
        // every one of them so either control actually closes the dialog.
        Array.prototype.forEach.call(modalEl.querySelectorAll('[data-ann-close]'), function (close) {
            close.addEventListener('click', function () {
                // Closing is not an acknowledgement: the notice returns on the
                // next sign-in and stays unread in the message center.
                suppressThisLogin();
                current = null;
                queue = [];
                modal.hide();
            });
        });
        var ackButton = modalEl.querySelector('[data-ann-ack]');
        if (ackButton) ackButton.addEventListener('click', function () {
            ack(current);
        });
        modalEl.addEventListener('hidden.bs.modal', function () {
            if (!suppressed() && current) suppressThisLogin();
        });

        panelEl = document.getElementById('nps-inbox-panel');
        panelToggle = document.getElementById('nps-inbox-toggle');
        if (panelToggle) panelToggle.addEventListener('click', function (event) {
            event.stopPropagation();
            setPanel(!panelOpen);
        });
        if (panelEl) panelEl.addEventListener('click', function (event) {
            var opener = event.target.closest ? event.target.closest('[data-inbox-open]') : null;
            if (opener) {
                event.preventDefault();
                openNotice(opener.getAttribute('data-inbox-open'));
            }
        });
        document.addEventListener('click', function (event) {
            if (!panelOpen) return;
            if (panelEl && panelEl.contains(event.target)) return;
            if (panelToggle && panelToggle.contains(event.target)) return;
            setPanel(false);
        });
        document.addEventListener('keydown', function (event) {
            if (event.key === 'Escape' && panelOpen) {
                setPanel(false);
                if (panelToggle) panelToggle.focus();
            }
        });

        var languageMenu = document.getElementById('languagemenu');
        if (languageMenu && languageMenu.nextElementSibling) {
            languageMenu.nextElementSibling.addEventListener('click', function () {
                window.setTimeout(function () {
                    syncLanguage();
                    renderPanel();
                }, 60);
            });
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
            for (var j = 0; j < inbox.length; j++) {
                if (inbox[j].id === String(id)) {
                    ack({ id: String(id), fromQueue: false, acked: inbox[j].acked });
                    return;
                }
            }
        },
        syncLanguage: syncLanguage,
        refreshPanel: renderPanel
    };

    function boot() {
        bind();
        loadInbox();
        renderPanel();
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
