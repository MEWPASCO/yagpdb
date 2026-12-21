// AVARIA: size of the whole dashboard, in the menu behind your name. Remembered per browser.
// "Auto" is done by avaria-theme.css and follows the width of the window, so it also changes between monitors.
// Loaded in the <head>, so the page never shows in the wrong size first.
(function () {
	const KEY = 'avaria-size', STEPS = [80, 90, 100, 110, 120, 130, 140, 150, 175, 200], root = document.documentElement;
	let store;
	try { store = window.localStorage; } catch (e) { /* blocked: the size works until the page is closed */ }

	let size = null; // null = auto
	function apply(value) {
		size = STEPS.includes(value) ? value : null;
		if (size) root.style.setProperty('--av-zoom', size / 100);
		else root.style.removeProperty('--av-zoom');
	}
	const read = () => { try { return Number(store.getItem(KEY)); } catch (e) { return null; } };
	const current = () => Math.round(parseFloat(getComputedStyle(root).getPropertyValue('--av-zoom')) * 100) || 100;
	apply(read());

	document.addEventListener('DOMContentLoaded', function () {
		const list = document.querySelector('#userbox .dropdown-menu ul');
		if (!list) return;
		const row = document.createElement('li');
		row.className = 'av-size';
		row.innerHTML = '<span>Size</span>' +
			'<button type="button" data-step="-1" aria-label="Smaller" title="Smaller">&minus;</button>' +
			'<output aria-live="polite"></output>' +
			'<button type="button" data-step="1" aria-label="Bigger" title="Bigger">+</button>' +
			'<button type="button" class="av-size-auto" title="Follow the size of the window">Auto</button>';
		list.prepend(row);
		const out = row.querySelector('output'), auto = row.querySelector('.av-size-auto');

		function show() {
			const now = current();
			out.textContent = now + '%';
			auto.setAttribute('aria-pressed', String(size === null));
			row.querySelector('[data-step="-1"]').disabled = now <= STEPS[0];
			row.querySelector('[data-step="1"]').disabled = now >= STEPS[STEPS.length - 1];
		}
		function set(value) {
			apply(value);
			try { size ? store.setItem(KEY, size) : store.removeItem(KEY); } catch (e) { /* not remembered */ }
			show();
			window.dispatchEvent(new Event('resize')); // editors and the sidebar measure themselves again
		}
		row.addEventListener('click', function (e) {
			e.stopPropagation(); // keeps the menu open
			const button = e.target.closest('button');
			if (!button) return;
			if (button === auto) return set(null);
			const now = current();
			set(button.dataset.step === '1' ? STEPS.find(s => s > now) : STEPS.findLast(s => s < now));
		});
		window.addEventListener('resize', show);
		// another tab changed it
		window.addEventListener('storage', e => { if (e.key === KEY) { apply(read()); show(); } });
		show();
	});
})();
