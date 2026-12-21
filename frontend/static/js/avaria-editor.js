// AVARIA: makes the template editors nicer to use. Applies to every CodeMirror on a page through an
// init hook, so codemirror_setup.js stays as it is. Loaded by "codemirror_assets" unless the classic look is on.
(function () {
	'use strict';

	var OPENERS = { 'if': 1, 'with': 1, 'range': 1, 'while': 1, 'define': 1, 'block': 1, 'try': 1 };
	var WORDS = ['block', 'break', 'catch', 'continue', 'define', 'else', 'end', 'if', 'range', 'return', 'template', 'try', 'while', 'with',
		'true', 'false', 'nil', 'and', 'or', 'not', 'eq', 'ne', 'lt', 'le', 'gt', 'ge', 'len', 'index', 'call'];
	var USER = ['ID', 'Username', 'Globalname', 'Mention', 'AvatarURL', 'BannerURL', 'String', 'Bot'];
	var GUILD = ['ID', 'Name', 'MemberCount', 'OwnerID', 'Icon', 'Banner', 'Description', 'Roles', 'Channels', 'Emojis'];
	var FIELDS = {
		User: USER, Author: USER, BotUser: USER, TargetUser: USER, Guild: GUILD, Server: GUILD,
		Channel: ['ID', 'Name', 'Topic', 'ParentID', 'OwnerID', 'IsThread', 'NSFW', 'Type'],
		Member: ['Nick', 'Roles', 'JoinedAt', 'User', 'PremiumSince', 'CommunicationDisabledUntil'],
		Message: ['ID', 'Content', 'Author', 'ChannelID', 'Attachments', 'Embeds', 'Timestamp', 'Mentions', 'Reactions', 'ReferencedMessage', 'Type']
	};

	// ---- checking: finds the mistakes that stop a template from being read at all ----

	// Returns {errors: [{from, to, msg}], blocks: [[[from, to], ...]]}, all as offsets in the text.
	function check(text) {
		var errors = [], blocks = [], stack = [], i = 0;
		function err(from, to, msg) { errors.push({ from: from, to: to, msg: msg }); }

		while ((i = text.indexOf('{{', i)) !== -1) {
			var start = i, comment = /^\{\{(-\s)?\s*\/\*/.exec(text.slice(i, i + 60));
			if (comment) {
				var close = text.indexOf('*/', i + comment[0].length);
				if (close === -1) { err(start, start + comment[0].length, 'This comment is never closed with */}}'); break; }
				i = close + 2;
				continue;
			}

			var j = i + 2, parens = [], ended = false, broken = false;
			while (j < text.length) {
				var ch = text[j];
				if (ch === '"' || ch === '`' || ch === "'") {
					var k = j + 1;
					while (k < text.length && text[k] !== ch && !(text[k] === '\n' && ch !== '`')) k += text[k] === '\\' && ch !== '`' ? 2 : 1;
					if (text[k] !== ch) { err(j, j + 1, 'This ' + ch + ' is never closed'); broken = true; break; }
					j = k + 1;
				} else if (ch === '(') { parens.push(j++); }
				else if (ch === ')') {
					if (!parens.length) { err(j, j + 1, 'This ) has no opening ('); broken = true; break; }
					parens.pop(); j++;
				} else if (text.substr(j, 2) === '}}') { ended = true; j += 2; break; }
				else if (text.substr(j, 2) === '{{') break;
				else j++;
			}
			if (broken) break;
			if (parens.length) { var p = parens.pop(); err(p, p + 1, 'This ( is never closed'); break; }
			if (!ended) { err(start, start + 2, 'This {{ is never closed with }}'); break; }
			i = j;

			var word = (/^\{\{(?:-\s)?\s*([a-z]+)\b/.exec(text.slice(start, j)) || [])[1], top = stack[stack.length - 1], range = [start, j];
			if (OPENERS[word]) stack.push({ word: word, parts: [range] });
			else if (word === 'else' || word === 'catch') {
				var ok = top && (word === 'catch' ? top.word === 'try' : top.word !== 'try' && top.word !== 'define' && top.word !== 'block');
				if (ok) top.parts.push(range);
				else err(start, j, word === 'catch' ? 'This catch has no {{try}}' : 'This else has no {{if}}');
			} else if (word === 'end') {
				if (!top) err(start, j, 'This end is one too many');
				else {
					stack.pop().parts.push(range);
					blocks.push(top.parts);
					if (top.word === 'try' && top.parts.length < 3) err(top.parts[0][0], top.parts[0][1], 'This try is missing its {{catch}}');
				}
			} else if ((word === 'break' || word === 'continue') && !stack.some(function (b) { return b.word === 'range' || b.word === 'while'; })) {
				err(start, j, 'This ' + word + ' is not inside a {{range}} or {{while}}');
			}
		}
		// after a broken tag the rest was not read, so the open blocks say nothing
		if (!errors.length) stack.forEach(function (b) { err(b.parts[0][0], b.parts[0][1], 'This ' + b.word + ' is missing its {{end}}'); });
		return { errors: errors, blocks: blocks };
	}

	window.AVARIAEditor = { check: check };
	var CM = window.CodeMirror;
	if (!CM) return;

	// ---- suggestions ----

	function pageFields() {
		// the variables a page explains next to its editor, e.g. {{ .URL }} for Twitch
		var out = {};
		document.querySelectorAll('#main-content code').forEach(function (c) {
			(c.textContent.match(/(^|[\s({])\.[A-Z]\w*/g) || []).forEach(function (m) { out[m.slice(m.indexOf('.') + 1)] = 1; });
		});
		return Object.keys(out);
	}

	function wordBefore(cm) {
		var cur = cm.getCursor(), tok = cm.getTokenAt(cur), state = tok.state;
		if (!state || !state.inTag || state.tokenize || tok.type === 'string' || tok.type === 'comment') return null;
		var m = /(\$\w*|(?:\.\w*)+|[A-Za-z]\w*)$/.exec(cm.getLine(cur.line).slice(0, cur.ch));
		return { cur: cur, word: m ? m[1] : '', before: cm.getLine(cur.line).slice(0, cur.ch - (m ? m[1].length : 0)) };
	}

	function hint(cm) {
		var w = wordBefore(cm);
		if (!w) return null;
		var typed = w.word, list = [], kind = 'function', text = cm.getValue();

		if (typed[0] === '$') {
			kind = 'variable';
			list = text.match(/\$[A-Za-z_]\w*/g) || [];
		} else if (typed[0] === '.') {
			kind = 'field';
			var parts = typed.split('.');
			typed = parts.pop();
			var parent = parts[parts.length - 1];
			if (parent) list = FIELDS[parent] || [];
			else if (!/[\w)\]]$/.test(w.before)) list = pageFields().concat(['User', 'Guild', 'Channel', 'Member']);
		} else {
			list = WORDS.concat(Object.keys(window.yagFuncs || {}));
		}

		var low = typed.toLowerCase(), seen = {}, starts = [], has = [];
		list.forEach(function (name) {
			if (seen[name] || name === typed) return;
			seen[name] = 1;
			var at = name.toLowerCase().indexOf(low);
			if (at === 0) starts.push(name);
			else if (at > 0 && low.length > 1) has.push(name);
		});
		var sorted = starts.sort().concat(has.sort());
		if (!sorted.length) return null;
		return {
			from: CM.Pos(w.cur.line, w.cur.ch - typed.length), to: w.cur,
			list: sorted.map(function (name) {
				return { text: name, displayText: name, className: 'av-hint av-hint-' + (WORDS.indexOf(name) !== -1 && kind === 'function' ? 'word' : kind) };
			})
		};
	}

	// ---- own colours for {{ }}, $variables and .Fields, the rest comes from codemirror_yagtemplate.js ----

	var base = CM.modes.yagtemplate;
	CM.defineMode('yagtemplate', function (config, options) {
		var mode = base(config, options), token = mode.token;
		mode.token = function (stream, state) {
			if (!state.tokenize) {
				if (!state.inTag && !stream.match(/^\{\{-?\s*\/\*/, false) && stream.match(/^\{\{(-(?=\s))?/)) { state.inTag = true; return 'av-delim'; }
				if (state.inTag) {
					if (stream.match(/^-?\}\}/)) { state.inTag = false; return 'av-delim'; }
					if (stream.match(/^\$\w*/)) return 'av-var';
					if (stream.match(/^\.[A-Za-z]\w*/)) return 'av-field';
				}
			}
			return token(stream, state);
		};
		return mode;
	});

	// ---- the bar under each editor ----

	function button(icon, title, run) {
		var b = document.createElement('button');
		b.type = 'button';
		b.title = title;
		b.setAttribute('aria-label', title);
		b.innerHTML = '<i class="fas ' + icon + '"></i>';
		b.addEventListener('click', run);
		return b;
	}

	function fullscreen(cm, on) {
		cm.setOption('fullScreen', on);
		var b = cm.getWrapperElement().querySelector('.av-full i');
		if (b) b.className = 'fas ' + (on ? 'fa-compress' : 'fa-expand');
		cm.focus();
	}

	function saveAll() {
		// the same as pressing Save in the "unsaved changes" pop-up
		try { if (unsavedChangesStack.length) saveUnsavedChanges(); } catch (e) { /* page without that pop-up */ }
	}

	CM.defineInitHook(function (cm) {
		var bar = document.createElement('div'), problem = document.createElement('button'), place = document.createElement('span');
		var result = { errors: [], blocks: [] }, marks = [], errorMark = null, timer;
		bar.className = 'av-editor-bar';
		problem.type = 'button';
		problem.className = 'av-problem';
		problem.setAttribute('aria-live', 'polite');
		place.className = 'av-place';
		var full = button('fa-expand', 'Full screen (F11, Esc to leave)', function () { fullscreen(cm, !cm.getOption('fullScreen')); });
		full.className = 'av-full';
		bar.append(problem, place,
			button('fa-search', 'Find (Ctrl+F)', function () { cm.focus(); cm.execCommand('findPersistent'); }),
			button('fa-comment', 'Turn the selected lines into a comment, or back (Ctrl+/)', function () { cm.toggleComment(); cm.focus(); }),
			full);
		cm.getWrapperElement().appendChild(bar);

		cm.setOption('matchBrackets', true);
		cm.setOption('autoCloseBrackets', { pairs: '(){}""``', triples: '', explode: '' });
		cm.setOption('styleActiveLine', true);
		cm.setOption('highlightSelectionMatches', { minChars: 3, delay: 150 });
		cm.setOption('indentWithTabs', true);
		cm.setOption('indentUnit', 4);
		cm.setOption('hintOptions', { hint: hint, completeSingle: false });
		cm.addKeyMap({
			'Ctrl-F': 'findPersistent', 'Cmd-F': 'findPersistent',
			'Ctrl-/': 'toggleComment', 'Cmd-/': 'toggleComment', 'Shift-Ctrl-7': 'toggleComment',
			'Ctrl-S': saveAll, 'Cmd-S': saveAll,
			'F11': function () { fullscreen(cm, !cm.getOption('fullScreen')); },
			'Esc': function () { if (cm.getOption('fullScreen')) fullscreen(cm, false); else return CM.Pass; }
		});

		function showPlace() {
			var c = cm.getCursor();
			place.textContent = 'Line ' + (c.line + 1) + ', column ' + (c.ch + 1);
		}

		function showBlock() {
			marks.forEach(function (m) { m.clear(); });
			marks = [];
			if (cm.somethingSelected()) return;
			var at = cm.indexFromPos(cm.getCursor());
			result.blocks.some(function (parts) {
				if (!parts.some(function (p) { return at >= p[0] && at <= p[1]; })) return false;
				marks = parts.map(function (p) { return cm.markText(cm.posFromIndex(p[0]), cm.posFromIndex(p[1]), { className: 'av-block' }); });
				return true;
			});
		}

		function recheck() {
			result = check(cm.getValue());
			var first = result.errors[0];
			if (errorMark) errorMark.clear();
			errorMark = null;
			problem.textContent = '';
			if (first) {
				var from = cm.posFromIndex(first.from);
				errorMark = cm.markText(from, cm.posFromIndex(first.to), { className: 'av-error' });
				problem.textContent = 'Line ' + (from.line + 1) + ': ' + first.msg;
			}
			showBlock();
		}

		problem.addEventListener('click', function () {
			if (!result.errors.length) return;
			cm.setCursor(cm.posFromIndex(result.errors[0].from));
			cm.scrollIntoView(null, 60);
			cm.focus();
		});

		cm.on('changes', function () {
			result.blocks = []; // the old places no longer fit
			clearTimeout(timer);
			timer = setTimeout(recheck, 500);
		});
		cm.on('cursorActivity', function () { showPlace(); showBlock(); });
		cm.on('inputRead', function (_, change) {
			if (cm.state.completionActive || change.origin !== '+input' || !/^[\w.$]$/.test(change.text.join('\n'))) return;
			var w = wordBefore(cm);
			if (w && (/^[.$]/.test(w.word) || w.word.length > 1)) cm.showHint();
		});
		showPlace();
		recheck();
	});
})();
