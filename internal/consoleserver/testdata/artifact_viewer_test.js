const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

function script(file) {
  return fs.readFileSync(file, 'utf8').match(/<script[^>]*>([\s\S]+?)<\/script>/)[1];
}

const frame = {contentWindow: {}};
const document = {querySelector: () => frame};
const navigator = {userActivation: {isActive: false}};
const opened = [];
class EventTarget {
  addEventListener(name, callback, options) {
    this[options === true ? 'capture' : name] = callback;
  }
  removeEventListener(name) { delete this[name]; }
}
const viewer = new EventTarget();
viewer.open = (...args) => opened.push(args);
vm.runInNewContext(script('artifact_viewer.html'), {window: viewer, document, navigator, URL});
const connect = {source: frame.contentWindow, origin: 'null', data: 'kelos:links', ports: [{}]};
viewer.message({...connect, source: {}});
viewer.message({...connect, origin: 'https://example.org'});
viewer.message({...connect, data: 'other'});
assert.equal(connect.ports[0].onmessage, undefined);

const page = new EventTarget();
class Element extends EventTarget {
  constructor(href) { super(); this.href = href; }
  matches(selector) { return selector === 'a[href]' && this.href !== undefined; }
  getAttribute(name) { return this[name]; }
}
class Event {
  composedPath() { return [new Element(), this.link, document, page]; }
  preventDefault() { this.defaultPrevented = true; }
}
class MessageChannel {
  port2 = {};
  port1 = {postMessage: data => this.port2.onmessage({data})};
}
const parent = {postMessage(data, target, ports) {
  assert.equal(target, '*');
  viewer.message({...connect, data, ports});
}};
vm.runInNewContext(script('artifact_links.html'), {window: page, document, parent, Element, Event, EventTarget, AbortSignal, MessageChannel});
assert.equal(viewer.message, undefined);

function click(href, flags = {}) {
  const link = new Element(href);
  const event = Object.assign(new Event(), {link, isTrusted: true, defaultPrevented: false}, flags);
  page.capture(event);
  if (flags.replacement) link.href = flags.replacement;
  event.currentTarget = link;
  link.click?.(event);
  if (!event.cancelBubble) {
    event.currentTarget = page;
    page.click?.(event);
  }
  return event.defaultPrevented;
}
const example = fs.readFileSync('../../docs/reference.md', 'utf8').match(/<a href="([^"]+)">PR #2023<\/a>/)[1];
click(example);
navigator.userActivation.isActive = true;
assert.equal(click('#details'), false);
assert.equal(click(undefined), false);
click('#details', {replacement: example});
click(example, {isTrusted: false});
click(example, {defaultPrevented: true});
click(example, {cancelBubble: true, defaultPrevented: true});
for (const url of [
  'javascript:alert(1)', 'data:text/html,test', 'file:///test', '//example.org', '/relative',
  'https:example.org', 'https:///example.org', 'https://a:b@example.org', 'http://@example.org',
  'https://example.org:invalid/', 'https://ex\nample.org/', 'https://example.org\\@other.org/',
  'https://example.org@evil.com', 'https://example.org/a\x00b', 'mailto:test@example.org',
]) click(url);
assert.deepEqual(opened, []);
assert.equal(click(example, {cancelBubble: true}), true);
assert.deepEqual(opened.pop(), [example, '_blank', 'noopener,noreferrer']);
for (const url of [example, 'http://example.org', 'https://github.com/a_b/repo/pull/1', 'https://EXAMPLE.org:443/a/../b?q=x#details']) {
  assert.equal(click(url), true);
  assert.deepEqual(opened.pop(), [new URL(url).href, '_blank', 'noopener,noreferrer']);
}
