const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

class TestNode {
  constructor(tag, bounds = {top: 20, right: 260, bottom: 52, width: 32, height: 32}) {
    this.tag = tag;
    this.bounds = bounds;
    this.children = [];
    this.listeners = new Map();
    this.attributes = new Map();
    this.classes = new Set();
    this.dataset = {};
    this.style = {};
    this.hidden = false;
    this.disabled = false;
    this.draggable = false;
    this._text = '';
  }

  append(...nodes) {
    this.children.push(...nodes);
  }

  replaceChildren(...nodes) {
    this.children = [...nodes];
  }

  querySelectorAll(selector) {
    assert.ok(selector.startsWith('.'), `Unsupported selector: ${selector}`);
    const className = selector.slice(1);
    const matches = [];
    for (const child of this.children) {
      if (child.classes?.has(className)) matches.push(child);
      matches.push(...(child.querySelectorAll?.(selector) || []));
    }
    return matches;
  }

  addEventListener(type, listener) {
    const listeners = this.listeners.get(type) || [];
    listeners.push(listener);
    this.listeners.set(type, listeners);
  }

  async dispatch(type, event = {}) {
    for (const listener of this.listeners.get(type) || []) await listener(event);
  }

  setAttribute(name, value) {
    this.attributes.set(name, String(value));
  }

  removeAttribute(name) {
    this.attributes.delete(name);
  }

  getBoundingClientRect() {
    return this.bounds;
  }

  focus() {
    global.document.activeElement = this;
  }

  contains(target) {
    return this === target || this.children.some(child => child.contains?.(target));
  }

  set className(value) {
    this.classes = new Set(String(value).split(/\s+/).filter(Boolean));
  }

  get className() {
    return [...this.classes].join(' ');
  }

  get classList() {
    return {
      add: (...names) => names.forEach(name => this.classes.add(name)),
      remove: (...names) => names.forEach(name => this.classes.delete(name)),
      contains: name => this.classes.has(name),
    };
  }

  set textContent(value) {
    this._text = String(value);
    this.children = [];
  }

  get textContent() {
    return this.children.length ? this.children.map(child => child.textContent).join('') : this._text;
  }
}

global.document = {
  activeElement: null,
  createElement: tag => new TestNode(tag),
  createElementNS: (_, tag) => new TestNode(tag),
};
global.window = {
  confirm: () => true,
  innerHeight: 800,
  innerWidth: 400,
  setTimeout,
};

global.sessionAttentionLabel = session => session.attention || '';

const application = fs.readFileSync(path.join(__dirname, '..', 'web', 'app.js'), 'utf8');
const index = fs.readFileSync(path.join(__dirname, '..', 'web', 'index.html'), 'utf8');
const styles = fs.readFileSync(path.join(__dirname, '..', 'web', 'styles.css'), 'utf8');

function applicationSlice(start, end) {
  const startIndex = application.indexOf(start);
  const endIndex = application.indexOf(end, startIndex);
  assert.notEqual(startIndex, -1, `${start} not found`);
  assert.notEqual(endIndex, -1, `${end} not found`);
  return application.slice(startIndex, endIndex);
}

vm.runInThisContext(applicationSlice('function errorMessage', 'function requireElements'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function graphSVG', 'function renderConnectedResources'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function sessionKey', 'function selectedSubsession'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function createSessionListItem', 'function sectionLabel'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('async function requestSessionLifecycleAction', 'function createWelcome'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function closeSessionSectionEditor', 'function renderSelectedSessionSection'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('async function deleteSession', 'elements.resumeButton.addEventListener'), {filename: 'app.js'});

global.sessionDisplayStatus = () => 'Ready';
global.createSessionTimestamp = (session, compact, className) => {
  if (!session.timestamp) return null;
  const time = new TestNode('time');
  time.className = className;
  time.textContent = session.timestamp;
  return time;
};
global.providerLabel = provider => provider;
global.createPullRequestLink = () => null;
global.configureSessionDrag = () => {};
global.appendSessionConversations = () => {};
global.selectedSubsession = () => '';
global.selectSession = () => {};

function resetHarness() {
  global.elements = {
    list: new TestNode('div'),
    sessionActionsMenu: new TestNode('div', {top: 0, right: 0, bottom: 0, width: 204, height: 230}),
    sessionActionRename: new TestNode('button'),
    sessionActionSection: new TestNode('button'),
    sessionActionNotifications: new TestNode('button'),
    sessionNotificationsLabel: new TestNode('span'),
    sessionActionArtifact: new TestNode('button'),
    sessionArtifacts: new TestNode('button'),
    artifactCount: new TestNode('span'),
    sessionActionLifecycle: new TestNode('button'),
    sessionActionReset: new TestNode('button'),
    sectionForm: new TestNode('form'),
    sectionChoice: new TestNode('select'),
    newSessionButton: new TestNode('button'),
  };
  elements.sessionActionNotifications.append(elements.sessionNotificationsLabel);
  elements.sessionActionsMenu.append(elements.sessionActionRename, elements.sessionActionSection, elements.sessionActionNotifications, elements.sessionActionLifecycle, elements.sessionActionReset);
  elements.sessionActionsMenu.hidden = true;
  document.activeElement = null;
  global.state = {
    namespace: 'default',
    sessions: [],
    selected: null,
    currentView: null,
    namespaceGeneration: 0,
    sessionListGeneration: 0,
    suspendingSession: false,
    resumingSession: false,
    sessionActionKey: '',
    sessionActionTrigger: null,
    notificationUpdates: new Set(),
    sectionAssignments: new Set(),
  };
}

async function testEverySessionRowHasActionsMenu() {
  resetHarness();
  const session = {namespace: 'default', name: 'review', provider: 'codex'};
  state.sessions = [session];

  const item = createSessionListItem(session);
  const actions = item.children.find(child => child.className === 'session-item-actions');

  assert.ok(actions);
  assert.equal(actions.textContent, '…');
  assert.equal(actions.attributes.get('aria-label'), 'Actions for review');
  assert.equal(actions.attributes.get('aria-haspopup'), 'menu');
  assert.equal(actions.attributes.get('aria-expanded'), 'false');

  let stopped = false;
  await actions.dispatch('click', {stopPropagation: () => { stopped = true; }});
  assert.equal(stopped, true);
  assert.equal(state.sessionActionKey, sessionViewKey(session));
  assert.equal(elements.sessionActionsMenu.hidden, false);
  assert.equal(elements.sessionActionLifecycle.textContent, 'Suspend');
  assert.equal(elements.sessionActionNotifications.disabled, true);
  assert.equal(elements.sessionActionArtifact.hidden, true);
  state.artifactNamespace = 'default';
  updateSessionActionsMenu({...session, uid: 'uid-a'});
  assert.equal(elements.sessionActionArtifact.hidden, false);
  updateSessionActionsMenu({...session, uid: 'uid-a', namespace: 'other'});
  assert.equal(elements.sessionActionArtifact.hidden, true);
  assert.equal(actions.attributes.get('aria-expanded'), 'true');
  assert.equal(document.activeElement, elements.sessionActionRename);

  await actions.dispatch('click', {stopPropagation() {}});
  assert.equal(elements.sessionActionsMenu.hidden, true);
  assert.equal(actions.attributes.get('aria-expanded'), 'false');
  assert.equal(document.activeElement, actions);
}

async function testSessionDragDoesNotCaptureActions() {
  resetHarness();
  const session = {namespace: 'default', name: 'review', provider: 'codex'};
  state.sessions = [session];

  let dragHandle;
  const configureDrag = global.configureSessionDrag;
  global.configureSessionDrag = (item, handle) => {
    assert.equal(item.draggable, false);
    dragHandle = handle;
  };
  const item = createSessionListItem(session, true);
  global.configureSessionDrag = configureDrag;
  const select = item.children.find(child => child.className === 'session-item-select');
  const actions = item.children.find(child => child.className === 'session-item-actions');

  assert.equal(select.draggable, true);
  assert.equal(dragHandle, select);
  assert.equal(actions.draggable, false);
  await actions.dispatch('click', {stopPropagation() {}});
  assert.equal(elements.sessionActionsMenu.hidden, false);
}

async function testSessionRowOpensMainConversation() {
  resetHarness();
  const session = {namespace: 'default', name: 'review', provider: 'codex'};
  const item = createSessionListItem(session);
  const select = item.children.find(child => child.className === 'session-item-select');
  const requests = [];
  const selectSession = global.selectSession;
  global.selectSession = (...args) => requests.push(args);
  try {
    await select.dispatch('click');
    assert.deepEqual(requests, [[session, true, {subsessionID: ''}]]);
  } finally {
    global.selectSession = selectSession;
  }
}

function testOpenMenuSurvivesSessionRefresh() {
  resetHarness();
  const session = {namespace: 'default', name: 'review', provider: 'codex', uid: 'review-1'};
  state.sessions = [session];
  const firstItem = createSessionListItem(session);
  openSessionActionsMenu(session, firstItem.children[1]);

  const refreshed = {...session, displayName: 'Review CI', resetting: true, idleSuspended: true, alertsMuted: true};
  state.sessions = [refreshed];
  state.sessionActionTrigger = null;
  const refreshedItem = createSessionListItem(refreshed);
  syncSessionActionsMenu();

  const refreshedActions = refreshedItem.children[1];
  assert.equal(elements.sessionActionsMenu.hidden, false);
  assert.equal(elements.sessionActionsMenu.attributes.get('aria-label'), 'Actions for Review CI');
  assert.equal(elements.sessionActionLifecycle.textContent, 'Resume');
  assert.equal(elements.sessionNotificationsLabel.textContent, 'Unmute notifications');
  assert.equal(elements.sessionActionReset.disabled, true);
  assert.equal(refreshedActions.attributes.get('aria-expanded'), 'true');

  state.sessions = [{...refreshed, uid: 'review-2'}];
  syncSessionActionsMenu();
  assert.equal(elements.sessionActionsMenu.hidden, true);
}

function setupArtifacts() {
  resetHarness();
  state.consoleView = 'sessions';
  state.namespace = state.artifactNamespace = 'team';
  state.selected = {namespace: 'team', name: 'worker', uid: '2'};
  state.sessions = [state.selected];
  const nodes = {};
  global.requiredElement = selector => nodes[selector] ??= new TestNode('div');
  const dialog = requiredElement('#artifact-dialog');
  dialog.showModal = () => { dialog.open = true; };
  dialog.close = () => { dialog.open = false; };
  vm.runInThisContext(applicationSlice('elements.sessionArtifacts.addEventListener', 'elements.sessionActionLifecycle.addEventListener'));
  return dialog;
}

async function testArtifactDialog() {
  const dialog = setupArtifacts();
  const requests = [];
  const endpoint = '/api/sessions/team/worker/artifacts/2';
  const session = state.selected;
  const pages = [{name: 'design', id: 'design-id'}, {name: 'status', id: 'status-id'}];
  window.location = {origin: 'https://console.example'};
  pages[0].revision = 'first';
  let artifacts = [];
  let canManage = true;
  global.api = async (path, {method, headers, signal}) => {
    assert.equal(!!signal, method === 'GET');
    requests.push([path, method, headers]);
    if (path.endsWith('/share')) {
      artifacts[0] = method === 'PUT' ? {...pages[0], shareID: 'shared-id', revision: 'second'} : {...pages[0], shareID: '', revision: 'third'};
    } else if (method === 'DELETE') {
      artifacts = artifacts.filter(page => !path.endsWith('/' + page.id));
    }
    return {canManage, artifacts, limit: 8};
  };
  syncSessionArtifacts();
  await Promise.resolve();
  assert.equal(elements.sessionArtifacts.hidden, false);
  assert.equal(elements.artifactCount.textContent, '');
  await elements.sessionArtifacts.dispatch('click');
  assert.equal(dialog.open, true);
  const list = requiredElement('#artifact-list');
  const reload = requiredElement('#artifact-refresh');
  assert.doesNotMatch(index, /artifact-toggle/);
  assert.equal(requiredElement('#artifact-instructions').hidden, false);
  artifacts = pages;
  await reload.onclick();
  assert.equal(elements.artifactCount.textContent, '2');
  assert.equal(requiredElement('#artifact-limit').textContent, '2 of 8 pages · 1 MiB per page');
  assert.equal(list.children.length, 2);
  const [details, open, copy, share, remove] = list.children[0].children;
  assert.equal(details.children[0].textContent, 'design');
  assert.equal(open.href, '/artifacts/design-id/');
  let copied;
  global.writeClipboardText = async value => { copied = value; };
  await copy.onclick();
  assert.equal(copied, open.href);
  window.confirm = () => false;
  await remove.onclick();
  await share.onclick();
  assert.deepEqual(requests.map(([path, method]) => [path, method]), [
    [endpoint, 'GET'], [endpoint, 'GET'], [endpoint, 'GET'],
  ]);
  window.confirm = prompt => {
    assert.match(prompt, /Anyone with the link.*this version without signing in/);
    assert.match(prompt, /Changing the content.*invalidate/);
    return true;
  };
  await share.onclick();
  assert.deepEqual(requests.at(-1), [endpoint + '/design-id/share', 'PUT', {'If-Match': '"first"'}]);
  const [access, copyShared, stop] = list.children[0].children.at(-1).children;
  assert.equal(access.textContent, 'Anyone with the link');
  await copyShared.onclick();
  assert.equal(copied, 'https://console.example/shared-artifacts/shared-id/');
  await list.children[0].children[2].onclick();
  assert.equal(copied, open.href);
  await stop.onclick();
  assert.deepEqual(requests.at(-1), [endpoint + '/design-id/share', 'DELETE', {'If-Match': '"second"'}]);
  assert.equal(list.children[0].children[3].textContent, 'Share…');
  window.confirm = () => true;
  await list.children[0].children.at(-1).onclick();
  assert.deepEqual(requests.at(-1), [endpoint + '/design-id', 'DELETE', {}]);
  assert.equal(list.children.length, 1);
  assert.equal(elements.artifactCount.textContent, '1');
  assert.equal(list.children[0].children[1].href, '/artifacts/status-id/');

  canManage = false;
  artifacts = pages;
  openArtifactDialog(session);
  await Promise.resolve();
  assert.equal(requiredElement('#artifact-instructions').hidden, true);
  assert.match(requiredElement('#artifact-description').textContent, /View only/);
  assert.equal(list.children[0].children.length, 3);
  const [, viewerOpen, viewerCopy] = list.children[1].children;
  assert.equal(viewerOpen.attributes.get('aria-label'), 'Open status');
  assert.equal(viewerOpen.href, '/artifacts/status-id/');
  assert.equal(viewerOpen.rel, 'noopener noreferrer');
  assert.equal(viewerCopy.attributes.get('aria-label'), 'Copy private link for status');
  await viewerCopy.onclick();
  assert.equal(copied, viewerOpen.href);
  state.selected = null;
  syncSessionArtifacts();
  assert.equal(dialog.open, false);
  assert.equal(list.children.length, 0);
}

async function testArtifactDiscovery() {
  const dialog = setupArtifacts();
  const session = state.selected;
  const requests = [];
  global.api = (path, {signal, method}) => new Promise((resolve, reject) => {
    requests.push({path, signal, method, resolve, reject});
  });
  const settings = {canManage: false, artifacts: [{name: 'one', id: 'page'}]};
  const count = elements.artifactCount;
  const list = requiredElement('#artifact-list');
  state.consoleView = 'sessionGraph';
  syncSessionArtifacts();
  state.consoleView = 'sessions';
  state.selected = {...session, uid: ''};
  syncSessionArtifacts();
  state.selected = {...session, namespace: 'other'};
  syncSessionArtifacts();
  assert.equal(requests.length, 0);

  state.selected = session;
  syncSessionArtifacts();
  state.selected = {...session, lastActivityAt: '2026-01-02T03:04:05Z'};
  syncSessionArtifacts();
  assert.equal(requests.length, 1);
  assert.equal(requests[0].method, 'GET');
  const replacement = {...session, uid: '3'};
  state.sessions = [replacement];
  state.selected = replacement;
  syncSessionArtifacts();
  assert.ok(requests[0].signal.aborted);
  assert.equal(requests[1].path, '/api/sessions/team/worker/artifacts/3');
  requests[1].resolve(settings);
  requests[0].resolve({...settings, artifacts: []});
  await Promise.resolve();
  assert.equal(count.textContent, '1');
  replacement.lastNotification = {type: 'TurnCompleted', id: 'turn'};
  syncSessionArtifacts();
  assert.equal(count.textContent, '');
  openArtifactDialog(replacement);
  assert.ok(requests[2].signal.aborted);
  requests[3].resolve({...settings, artifacts: []});
  requests[2].resolve(settings);
  await Promise.resolve();
  assert.equal(count.textContent, '');
  assert.match(requiredElement('#artifact-description').textContent, /Refresh after publishing/);
  const reload = requiredElement('#artifact-refresh');
  const refreshed = reload.onclick();
  await reload.onclick();
  assert.equal(requests.length, 5);
  requests[4].resolve(settings);
  await refreshed;
  assert.equal(count.textContent, '1');
  assert.equal(list.children.length, 1);
  const failed = reload.onclick();
  assert.equal(count.textContent, '');
  assert.equal(list.children.length, 0);
  requests[5].reject(new Error('Access denied'));
  await failed;
  assert.equal(requiredElement('#artifact-message').textContent, 'Access denied');
  const pending = reload.onclick();
  state.namespace = 'other';
  syncSessionArtifacts();
  assert.ok(requests[6].signal.aborted);
  assert.equal(dialog.open, false);
  assert.equal(elements.sessionArtifacts.hidden, true);
  requests[6].resolve(settings);
  await pending;
  assert.equal(list.children.length, 0);
  assert.equal(count.textContent, '');
}

async function testArtifactTabReturnAndRetry() {
  const dialog = setupArtifacts();
  let reads = 0;
  let unavailable = false;
  global.api = async () => {
    reads++;
    if (unavailable) throw new Error('Temporarily unavailable');
    return {canManage: false, artifacts: [{name: 'design', id: 'page'}]};
  };
  syncSessionArtifacts();
  await elements.sessionArtifacts.dispatch('click');
  document.hidden = true;
  syncSessionArtifacts();
  document.hidden = false;
  syncSessionArtifacts();
  assert.equal(reads, 2);
  assert.equal(elements.sessionArtifacts.hidden, false, 'The dialog needs a visible focus target before close');
  assert.equal(requiredElement('#artifact-list').children.length, 1);
  dialog.close();
  dialog.onclose();
  await Promise.resolve();
  assert.equal(elements.artifactCount.textContent, '1');

  await elements.sessionArtifacts.dispatch('click');
  unavailable = true;
  await requiredElement('#artifact-refresh').onclick();
  assert.equal(elements.artifactCount.textContent, '');
  unavailable = false;
  dialog.close();
  dialog.onclose();
  await Promise.resolve();
  assert.equal(elements.artifactCount.textContent, '1');
  state.selected = null;
  syncSessionArtifacts();
}

async function testReopenDuringArtifactRemoval() {
  const dialog = setupArtifacts();
  const list = requiredElement('#artifact-list');
  let finish;
  const requests = [];
  const published = {canManage: true, artifacts: [{name: 'design', id: 'page'}]};
  const removed = {canManage: true, artifacts: []};
  global.api = (path, {method, signal}) => {
    if (signal?.aborted) return Promise.reject(signal.reason);
    requests.push(method);
    if (method === 'DELETE') return new Promise(resolve => { finish = resolve; });
    return Promise.resolve(finish ? removed : published);
  };
  syncSessionArtifacts();
  await elements.sessionArtifacts.dispatch('click');
  list.children[0].children.at(-1).onclick();
  assert.equal(elements.artifactCount.textContent, '');
  assert.equal(list.children.length, 0);
  dialog.close();
  dialog.onclose();
  await elements.sessionArtifacts.dispatch('click');
  assert.deepEqual(requests, ['GET', 'GET', 'DELETE']);
  finish(removed);
  await new Promise(setImmediate);
  assert.deepEqual(requests, ['GET', 'GET', 'DELETE', 'GET']);
  assert.equal(list.children.length, 0);
  assert.equal(elements.artifactCount.textContent, '');
  state.sessions = [{...state.selected, uid: 'other'}];
  state.selected = state.sessions[0];
  syncSessionArtifacts();
  assert.equal(dialog.open, false);
}

async function testSessionNotifications() {
  resetHarness();
  const selected = {namespace: 'team', name: 'selected', uid: '1'};
  const worker = {namespace: 'team', name: 'worker', uid: '2', timestamp: '5m', attention: 'Completed · Unread'};
  state.sessions = [selected, worker];
  state.selected = selected;
  global.renderSessions = () => elements.list.replaceChildren(...state.sessions.map(session => createSessionListItem(session)));
  const requests = [];
  const toasts = [];
  global.showToast = message => toasts.push(message);
  global.api = async (path, options) => {
    requests.push([path, options.method, JSON.parse(options.body)]);
    return requests.length === 1 ? {...worker, alertsMuted: true} : {namespace: 'team', name: 'worker', uid: '2'};
  };
  renderSessions();
  const trigger = () => sessionActionButtons()[1];
  openSessionActionsMenu(worker, trigger());
  assert.equal(elements.sessionNotificationsLabel.textContent, 'Mute notifications');
  assert.equal(elements.sessionActionNotifications.disabled, false);
  await runSessionMenuAction({detail: 0}, toggleSessionNotifications);
  assert.equal(document.activeElement, trigger());
  assert.equal(state.selected, selected);
  assert.equal(selected.alertsMuted, undefined);
  assert.equal(state.sessionListGeneration, 1);
  const recency = elements.list.querySelectorAll('.session-item-recency')[1];
  const [bell, time, dot] = recency.children;
  assert.equal(bell.className, 'session-notifications-muted');
  assert.equal(bell.title, 'Notifications muted for everyone');
  assert.equal(bell.attributes.get('role'), 'img');
  assert.equal(bell.attributes.get('aria-label'), bell.title);
  assert.equal(time.textContent, '5m');
  assert.equal(dot.className, 'session-attention-dot');

  state.selected = {...state.sessions[1]};
  openSessionActionsMenu(state.sessions[1], trigger());
  assert.equal(elements.sessionNotificationsLabel.textContent, 'Unmute notifications');
  await runSessionMenuAction({detail: 1}, toggleSessionNotifications);
  assert.equal(state.selected.alertsMuted, undefined);
  assert.equal(elements.list.querySelectorAll('.session-notifications-muted').length, 0);
  assert.deepEqual(requests, [
    ['/api/sessions/team/worker/notifications', 'PATCH', {uid: '2', alertsMuted: true}],
    ['/api/sessions/team/worker/notifications', 'PATCH', {uid: '2', alertsMuted: false}],
  ]);
  assert.deepEqual(toasts, ['Session notifications muted for everyone', 'Session notifications unmuted for everyone']);
}

async function testSessionNotificationErrorsAndStaleResponses() {
  resetHarness();
  const worker = {namespace: 'team', name: 'worker', uid: '1'};
  state.sessions = [worker];
  const toasts = [];
  global.showToast = message => toasts.push(message);
  let refreshes = 0;
  global.loadSessions = async () => { refreshes++; };
  global.api = async () => { throw Object.assign(new Error('Session replaced'), {status: 409}); };
  await toggleSessionNotifications(worker);
  assert.equal(refreshes, 1);
  assert.equal(worker.alertsMuted, undefined);

  global.api = async () => ({...worker, alertsMuted: true});
  const pending = toggleSessionNotifications(worker);
  openSessionActionsMenu(worker, createSessionListItem(worker).children[1]);
  assert.equal(elements.sessionActionNotifications.disabled, true);
  state.sessions = [{...worker, uid: '2'}];
  await pending;
  assert.equal(state.sessions[0].alertsMuted, undefined);
  assert.equal(elements.sessionActionsMenu.hidden, true);

  state.sessions = [worker];
  const switched = toggleSessionNotifications(worker);
  state.namespaceGeneration++;
  await switched;
  assert.equal(worker.alertsMuted, undefined);
  assert.equal(state.sessionListGeneration, 0);
  assert.deepEqual(toasts, ['Session replaced']);
}

async function testActionsCanTargetAnUnselectedSession() {
  resetHarness();
  const selected = {namespace: 'default', name: 'selected'};
  const target = {namespace: 'team-a', name: 'target'};
  state.sessions = [selected, target];
  state.selected = selected;
  state.sessionActionKey = sessionViewKey(target);
  assert.equal(sessionActionsTarget(), target);

  const requests = [];
  const discarded = [];
  const clearedDrafts = [];
  const clearedAttachments = [];
  let selectionChanges = 0;
  global.api = async (requestPath, options) => {
    requests.push({path: requestPath, options});
    return {...target, resetting: true};
  };
  global.discardSessionView = session => discarded.push(sessionKey(session));
  global.clearPromptDraft = session => clearedDrafts.push(sessionKey(session));
  global.clearAttachmentDraft = session => clearedAttachments.push(sessionKey(session));
  global.selectSession = () => { selectionChanges++; };
  global.loadSessions = async () => {};
  global.showToast = () => {};
  global.closeSocket = () => {};
  global.resetCurrentSessionView = () => {};

  await resetSession(target);
  await deleteSession(target);

  assert.deepEqual(requests.map(request => request.path), [
    '/api/sessions/team-a/target/reset',
    '/api/sessions/team-a/target',
  ]);
  assert.equal(requests[0].options.method, 'POST');
  assert.equal(requests[1].options.method, 'DELETE');
  assert.deepEqual(discarded, ['team-a/target', 'team-a/target']);
  assert.deepEqual(clearedDrafts, ['team-a/target', 'team-a/target']);
  assert.deepEqual(clearedAttachments, ['team-a/target', 'team-a/target']);
  assert.equal(selectionChanges, 0);
  assert.equal(state.selected, selected);
}

async function testLifecycleActionTargetsAnUnselectedSession() {
  resetHarness();
  const selected = {namespace: 'default', name: 'selected'};
  const target = {namespace: 'team-a', name: 'target', userSuspended: false};
  state.sessions = [selected, target];
  state.selected = selected;
  state.namespaceGeneration = 4;
  state.sessionActionKey = sessionViewKey(target);

  const requests = [];
  const toasts = [];
  let socketCloses = 0;
  global.api = async (requestPath, options) => {
    requests.push({path: requestPath, options});
    return {...target, userSuspended: requestPath.endsWith('/suspend')};
  };
  global.renderSessions = () => {};
  global.renderHeader = () => {};
  global.closeSocket = () => { socketCloses++; };
  global.connectSocket = () => {};
  global.setConnection = () => {};
  global.showToast = message => { toasts.push(message); };

  await runSessionMenuAction({detail: 1}, toggleSessionSuspension);
  state.sessionActionKey = sessionViewKey(state.sessions[1]);
  await runSessionMenuAction({detail: 1}, toggleSessionSuspension);

  assert.deepEqual(requests, [
    {path: '/api/sessions/team-a/target/suspend', options: {method: 'POST'}},
    {path: '/api/sessions/team-a/target/resume', options: {method: 'POST'}},
  ]);
  assert.deepEqual(toasts, ['Session suspend requested', 'Session resume requested']);
  assert.equal(socketCloses, 0);
  assert.equal(state.selected, selected);
  assert.equal(state.sessions[1].userSuspended, false);
}

async function testActionsUpdateTheSelectedSession() {
  resetHarness();
  const target = {namespace: 'team-a', name: 'target'};
  const resetting = {...target, resetting: true};
  state.sessions = [target];
  state.selected = target;
  state.currentView = {historyLoaded: true};

  const selections = [];
  let socketCloses = 0;
  let viewResets = 0;
  global.api = async requestPath => requestPath.endsWith('/reset') ? resetting : null;
  global.discardSessionView = () => {};
  global.clearPromptDraft = () => {};
  global.clearAttachmentDraft = () => {};
  global.selectSession = session => selections.push(session);
  global.loadSessions = async () => {};
  global.showToast = () => {};
  global.closeSocket = () => { socketCloses++; };
  global.resetCurrentSessionView = () => { viewResets++; };

  await resetSession(target);
  await deleteSession(target);

  assert.equal(socketCloses, 1);
  assert.equal(viewResets, 1);
  assert.equal(state.currentView, null);
  assert.deepEqual(selections, [resetting, null]);
}

async function testKeyboardActionsRestoreFocusAfterRefresh() {
  resetHarness();
  const target = {namespace: 'team-a', name: 'target', provider: 'codex'};
  const neighbor = {namespace: 'team-a', name: 'neighbor', provider: 'codex'};
  const render = sessions => {
    state.sessions = sessions;
    elements.list.replaceChildren(...sessions.map(session => createSessionListItem(session)));
  };

  render([target, neighbor]);
  const originalAction = elements.list.querySelectorAll('.session-item-actions')[0];
  openSessionActionsMenu(target, originalAction);
  await runSessionMenuAction({detail: 0}, async session => render([{...session, resetting: true}, neighbor]));

  const refreshedActions = elements.list.querySelectorAll('.session-item-actions');
  assert.notEqual(refreshedActions[0], originalAction);
  assert.equal(document.activeElement, refreshedActions[0]);

  openSessionActionsMenu(state.sessions[0], refreshedActions[0]);
  await runSessionMenuAction({detail: 0}, async () => render([neighbor]));
  assert.equal(document.activeElement, elements.list.querySelectorAll('.session-item-actions')[0]);
}

async function testKeyboardActionRestoresFocusAfterRequestFailure() {
  resetHarness();
  const target = {namespace: 'team-a', name: 'target', provider: 'codex'};
  state.sessions = [target];
  elements.list.append(createSessionListItem(target));
  const action = elements.list.querySelectorAll('.session-item-actions')[0];
  openSessionActionsMenu(target, action);

  global.api = async () => { throw new Error('request failed'); };
  global.showToast = () => {};
  await runSessionMenuAction({detail: 0}, resetSession);

  assert.equal(document.activeElement, action);
}

function testMenuClosesWhenFocusLeaves() {
  resetHarness();
  const target = {namespace: 'team-a', name: 'target', provider: 'codex'};
  state.sessions = [target];
  const action = createSessionListItem(target).children[1];
  openSessionActionsMenu(target, action);

  handleSessionActionsFocusOut({relatedTarget: elements.sessionActionReset});
  assert.equal(elements.sessionActionsMenu.hidden, false);

  handleSessionActionsFocusOut({relatedTarget: new TestNode('button')});
  assert.equal(elements.sessionActionsMenu.hidden, true);
}

async function testTouchActionRunsBeforeMenuCloses() {
  resetHarness();
  const target = {namespace: 'team-a', name: 'target', provider: 'codex'};
  state.sessions = [target];
  const action = createSessionListItem(target).children[1];
  openSessionActionsMenu(target, action);

  let actionTarget;
  handleSessionActionsFocusOut({relatedTarget: null});
  assert.equal(elements.sessionActionsMenu.hidden, false);
  await runSessionMenuAction({detail: 1}, async session => { actionTarget = session; });
  await new Promise(resolve => setTimeout(resolve, 0));

  assert.equal(actionTarget, target);
  assert.equal(elements.sessionActionsMenu.hidden, true);

  openSessionActionsMenu(target, action);
  document.activeElement = null;
  handleSessionActionsFocusOut({relatedTarget: null});
  await new Promise(resolve => setTimeout(resolve, 0));
  assert.equal(elements.sessionActionsMenu.hidden, true);
}

async function testSearchOpensMatchingConversation() {
  resetHarness();
  vm.runInThisContext(applicationSlice('function clearSessionSearch', 'function renderSessions'));
  const ready = {namespace: 'team', name: 'worker', phase: 'Ready'};
  state.sessions = [ready, {namespace: 'team', name: 'paused', displayName: 'Release planning', phase: 'Suspended'}];
  elements.sessionSearchInput = {value: ' Release '};
  global.location = {protocol: 'https:', host: 'console.example'};
  global.window.clearTimeout = clearTimeout;
  const requests = [];
  global.WebSocket = class {
    constructor(url) {
      this.url = url;
      queueMicrotask(() => this.onopen());
    }
    send(body) {
      requests.push([this.url, JSON.parse(body)]);
      this.onmessage({data: JSON.stringify({type: 'search', subsessions: [{id: 'child', name: 'Design'}]})});
    }
    close() {}
  };
  global.renderSessions = () => {
    elements.list.replaceChildren();
    if (state.sessionSearch) renderSessionSearch(state.sessionSearch);
  };
  await searchSessions();
  assert.deepEqual(requests, [['wss://console.example/api/sessions/team/worker/connect', {type: 'search', text: 'release'}]]);
  assert.deepEqual(elements.list.children.map(node => node.textContent), [
    'worker · Design', 'Release planning', '2 matching conversations. Message history unavailable for 1 session.',
  ]);
  let opened;
  global.selectSession = (...args) => { opened = args; };
  await elements.list.children[0].dispatch('click');
  assert.deepEqual(opened, [ready, true, {subsessionID: 'child'}]);
  clearSessionSearch();
  assert.equal(state.sessionSearch, null);
}

function testSectionActionOpensTouchEditorForTargetSession() {
  resetHarness();
  const selected = {namespace: 'default', name: 'selected', provider: 'codex'};
  const target = {namespace: 'team-a', name: 'target', provider: 'codex'};
  state.sessions = [selected, target];
  state.selected = selected;
  state.sessionActionKey = sessionViewKey(target);
  state.sessionActionTrigger = new TestNode('button');
  elements.sessionActionsMenu.hidden = false;
  global.selectSession = session => { state.selected = session; };
  let pickerOpenCount = 0;
  elements.sectionChoice.showPicker = () => { pickerOpenCount++; };

  openSessionSectionEditor(target);

  assert.equal(state.selected, target);
  assert.equal(elements.sessionActionsMenu.hidden, true);
  assert.equal(elements.sectionForm.classList.contains('mobile-open'), true);
  assert.equal(document.activeElement, elements.sectionChoice);
  assert.equal(pickerOpenCount, 1);

  closeSessionSectionEditor();
  assert.equal(elements.sectionForm.classList.contains('mobile-open'), false);
}

assert.match(index, /id="session-actions-menu" role="menu"/);
assert.match(index, /id="session-action-rename"[^>]+role="menuitem"/);
assert.match(index, /id="session-action-section"[^>]+role="menuitem"/);
assert.match(index, /id="session-action-notifications"[^>]+role="menuitem" aria-labelledby="session-notifications-label" aria-describedby="session-notifications-scope"/);
assert.match(index, /id="session-notifications-scope">For everyone in this Session</);
assert.match(index, /id="session-action-lifecycle"[^>]+role="menuitem"/);
assert.match(index, /id="session-action-reset"[^>]+role="menuitem"/);
assert.match(index, /id="session-action-delete"[^>]+role="menuitem"/);
const searchStyle = styles.match(/\.session-search\s*\{([^}]*)\}/)[1];
assert.match(searchStyle, /position:\s*sticky\b/);
assert.match(searchStyle, /top:\s*0;/);
assert.match(styles, /\.session-actions-menu button:focus-visible \{[^}]*outline: 2px solid var\(--accent-2\)/);
assert.match(application, /sessionActionLifecycle\.addEventListener\('click'/);
assert.match(application, /sessionActionSection\.addEventListener\('click'/);
assert.match(application, /sessionActionNotifications\.addEventListener\('click'[^}]+runSessionMenuAction\(event, toggleSessionNotifications\)/);
assert.match(application, /sessionActionsMenu\.addEventListener\('focusout'/);

testEverySessionRowHasActionsMenu()
  .then(() => testSessionRowOpensMainConversation())
  .then(() => testSessionDragDoesNotCaptureActions())
  .then(testArtifactDialog)
  .then(testArtifactDiscovery)
  .then(testArtifactTabReturnAndRetry)
  .then(testReopenDuringArtifactRemoval)
  .then(testSessionNotifications)
  .then(testSessionNotificationErrorsAndStaleResponses)
  .then(() => {
    testOpenMenuSurvivesSessionRefresh();
    return testActionsCanTargetAnUnselectedSession();
  })
  .then(() => testLifecycleActionTargetsAnUnselectedSession())
  .then(() => testActionsUpdateTheSelectedSession())
  .then(() => testKeyboardActionsRestoreFocusAfterRefresh())
  .then(() => testKeyboardActionRestoresFocusAfterRequestFailure())
  .then(() => testTouchActionRunsBeforeMenuCloses())
  .then(() => {
    testMenuClosesWhenFocusLeaves();
    testSectionActionOpensTouchEditorForTargetSession();
  })
  .then(testSearchOpensMatchingConversation)
  .then(() => {
    process.stdout.write('Session actions tests passed\n');
  });
