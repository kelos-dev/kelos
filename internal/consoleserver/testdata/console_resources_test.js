const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

global.renderSessionAttentionCount = () => false;
global.scheduleCompletionRead = () => false;
global.syncSessionArtifacts = () => {};
global.updateConsoleLocation = () => {};

vm.runInThisContext(fs.readFileSync(path.join(__dirname, '..', 'web', 'dagre.min.js'), 'utf8'), {filename: 'dagre.min.js'});
global.window = {matchMedia: () => ({matches: false})};

const application = fs.readFileSync(path.join(__dirname, '..', 'web', 'app.js'), 'utf8');

function applicationSlice(start, end) {
  const startIndex = application.indexOf(start);
  const endIndex = application.indexOf(end, startIndex);
  assert.notEqual(startIndex, -1, `${start} not found`);
  assert.notEqual(endIndex, -1, `${end} not found`);
  return application.slice(startIndex, endIndex);
}

vm.runInThisContext(applicationSlice('function errorMessage', 'function requireElements'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function resourceLocation', 'function updateConsoleLocation'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('const allResourceKind', 'async function loadResources'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('async function loadResources', 'async function refreshConsole'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('async function refreshConsole', 'async function openResourceDetail'), {filename: 'app.js'});
vm.runInThisContext(applicationSlice('function resourceDetailTabs', 'const pendingCompletionReads'), {filename: 'app.js'});

vm.runInThisContext(applicationSlice('function addOption', 'function credentialTypeLabel'), {filename: 'app.js'});

vm.runInThisContext(applicationSlice('function renderSessions(', 'function createSessionListItem('), {filename: 'app.js'});

function testViewsWithoutNamespace() {
  const element = () => ({children: [], textContent: '', replaceChildren(...items) { this.children = items; }, append(...items) { this.children.push(...items); }});
  global.document = {createElement: element};
  global.state = {namespace: '', sessions: [], resourceGroups: []};
  global.elements = {summaryGrid: element(), recentResources: element(), list: element()};
  global.syncSessionActionsMenu = () => {};
  try {
    assert.equal(createResourceTable([]).textContent, 'Select a namespace to view resources.');
    renderSessions();
    assert.equal(elements.list.children[0].textContent, 'Select a namespace to view Sessions.');
  } finally {
    delete global.document;
    delete global.syncSessionActionsMenu;
    delete global.state;
    delete global.elements;
  }
}

function testReturningToSessionsRefreshesCurrentRequest() {
  let updates = 0;
  let resizes = 0;
  const navigationButton = () => ({setAttribute() {}, removeAttribute() {}});
  global.state = {consoleView: 'overview', selected: {}, sessions: []};
  global.elements = {
    overviewView: {hidden: false},
    sessionsView: {hidden: true},
    sessionGraphView: {hidden: true},
    resourcesView: {hidden: true},
    resourceDetailPanel: {hidden: true},
    adminView: {hidden: true},
    sessionSidebar: {hidden: true},
    overviewButton: navigationButton(),
    sessionsButton: navigationButton(),
    sessionGraphButton: navigationButton(),
    resourcesButton: navigationButton(),
    adminButton: navigationButton(),
  };
  global.updateCurrentRequest = () => { updates++; };
  global.resizeComposer = () => {
    assert.equal(elements.sessionsView.hidden, false);
    resizes++;
  };
  global.updateJumpToLatest = () => {};
  global.setSidebarOpen = () => {};

  setConsoleView('sessions');

  assert.equal(elements.sessionsView.hidden, false);
  assert.equal(updates, 1);
  assert.equal(resizes, 1);
}

function testResourceInventorySupportsAllTypesAndSearch() {
  const collections = [
    {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [
      {name: 'fix-console', phase: 'Running', message: 'Agent is working', createdAt: '2026-08-22T12:00:00Z'},
    ]},
    {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [
      {name: 'kelos', createdAt: '2026-08-21T12:00:00Z'},
    ]},
  ];

  const allEntries = resourceEntries(collections, allResourceKind);
  assert.equal(allEntries.length, 2);
  assert.equal(allEntries[0].item.name, 'fix-console');
  assert.deepEqual(resourceEntries(collections, 'tasks'), [
    {collection: collections[0], item: collections[0].items[0]},
  ]);
  assert.deepEqual(filterResourceEntries(allEntries, 'WORKING'), [allEntries[0]]);
  assert.deepEqual(filterResourceEntries(allEntries, 'workspace'), [allEntries[1]]);
  assert.deepEqual(filterResourceEntries(allEntries, 'missing'), []);
}

function testResourceTableLinks() {
  const element = tag => ({
    tag, dataset: {}, children: [], listeners: {},
    append(...children) { this.children.push(...children); },
    setAttribute() {},
    addEventListener(event, listener) { this.listeners[event] = listener; },
  });
  global.document = {createElement: element};
  global.state = {namespace: 'team-a'};
  const collection = {resource: 'tasks', kind: 'Task', label: 'Tasks'};
  const item = {namespace: 'team-a', name: 'build'};
  const table = createResourceTable([{collection, item}]);
  const link = table.children[1].children[0].children[0].children[0];
  assert.equal(link.tag, 'a');
  assert.equal(link.href, '/namespaces/team-a/resources/tasks/build');
  assert.equal(link.textContent, 'build');
  let prevented = false;
  link.listeners.click({button: 0, ctrlKey: true, preventDefault() { prevented = true; }});
  assert.equal(prevented, false, 'Modified clicks must keep native link behavior');
  const openDetail = global.openResourceDetail;
  let opened;
  global.openResourceDetail = (collection, item) => { opened = {collection, item}; };
  try {
    link.listeners.click({button: 0, preventDefault() { prevented = true; }});
    assert.equal(prevented, true);
    assert.deepEqual(opened, {collection, item});
  } finally {
    global.openResourceDetail = openDetail;
    delete global.document;
  }
}

function testResourceLocations() {
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources'), {namespace: 'team-a', resource: undefined, name: undefined});
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources/tasks/build'), {namespace: 'team-a', resource: 'tasks', name: 'build'});
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources/tasks/build/'), {namespace: 'team-a', resource: 'tasks', name: 'build'});
  assert.equal(resourceLocation('/namespaces/team-a/resources/tasks'), null);
  assert.equal(resourceLocation('/namespaces/team-a/resources/tasks/build/extra'), null);
  assert.deepEqual(resourceLocation('/namespaces/team-a/resources/sessions/worker'), {namespace: 'team-a', resource: 'sessions', name: 'worker'});
  assert.equal(resourceLocation('/namespaces/team-a/sessions/worker'), null);
  assert.deepEqual(sessionLocation('/namespaces/team-a/sessions/worker'), {namespace: 'team-a', name: 'worker'});
  assert.deepEqual(sessionLocation('/namespaces/team-a/sessions/worker/'), {namespace: 'team-a', name: 'worker'});
  assert.deepEqual(sessionLocation('/namespaces/team-a/sessions'), {namespace: 'team-a', name: undefined});
  assert.equal(sessionLocation('/namespaces/team-a/resources/sessions/worker'), null);
}

function testResourceRelationshipHelpersResolveExistingAndMissingResources() {
  const task = {name: 'fix-console', namespace: 'default', phase: 'Running'};
  const collection = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task]};
  global.state = {
    namespace: 'default',
    resourceGroups: [{name: 'Workloads', resources: [collection]}],
  };

  assert.equal(resourceReferenceKey({resource: 'tasks', name: 'fix-console'}), 'tasks/fix-console');
  assert.deepEqual(resourceEntryForReference({resource: 'tasks', kind: 'Task', name: 'fix-console'}), {collection: {...collection, group: 'Workloads'}, item: task});
  assert.deepEqual(resourceEntryForReference({resource: 'workspaces', kind: 'Workspace', name: 'missing'}), {
    collection: {resource: 'workspaces', kind: 'Workspace', label: 'Workspace'},
    item: {name: 'missing', namespace: 'default', phase: 'Missing', missing: true},
  });

  const creates = {
    source: {resource: 'taskspawners', name: 'issues'},
    target: {resource: 'tasks', name: 'fix-console'},
    relationship: 'creates',
  };
  const uses = {
    source: {resource: 'tasks', name: 'fix-console'},
    target: {resource: 'workspaces', name: 'repository'},
    relationship: 'uses',
  };
  assert.deepEqual(resourceRelationshipsForFocus([creates, uses], 'tasks/fix-console'), {
    incoming: [creates],
    outgoing: [uses],
  });
}

function testResourceViewTabsSupportKeyboardNavigation() {
  let focused = false;
  let prevented = false;
  const diagramTab = {
    setAttribute(name, value) { this[name] = value; },
    click() { setResourceView('diagram'); },
    focus() { focused = true; },
  };
  const inventoryTab = {
    setAttribute(name, value) { this[name] = value; },
    click() { setResourceView('inventory'); },
    focus() {},
  };
  global.elements = {
    resourceDiagram: resourceElement(),
    resourceRelationshipFocus: resourceElement(),
    resourceDiagramTab: diagramTab,
    resourceInventoryTab: inventoryTab,
    resourceDiagramPanel: {hidden: false},
    resourceInventoryPanel: {hidden: true},
  };

  global.document = {createElement: resourceElement};
  global.state = {namespace: 'team-a', resourceGroups: [], resourceRelationships: []};
  setResourceView('inventory');
  assert.equal(elements.resourceDiagramPanel.hidden, true);
  assert.equal(elements.resourceInventoryPanel.hidden, false);
  assert.equal(inventoryTab['aria-selected'], 'true');

  handleResourceViewTabKeydown({
    target: inventoryTab,
    key: 'ArrowRight',
    preventDefault() { prevented = true; },
  });
  assert.equal(elements.resourceDiagramPanel.hidden, false);
  assert.equal(focused, true);
  assert.equal(prevented, true);
}

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return {promise, resolve, reject};
}

function resourceElement(tagName = 'div') {
  const classes = new Set();
  return {
    classList: {
      toggle(name, enabled) { if (enabled) classes.add(name); else classes.delete(name); },
      contains(name) { return classes.has(name); },
    },
    tagName, children: [], dataset: {}, attributes: {}, handlers: {}, value: '', textContent: '', hidden: false,
    append(...items) { this.children.push(...items); },
    replaceChildren(...items) { this.children = items; },
    setAttribute(name, value) {
      this.attributes[name] = value;
      if (name.startsWith('data-')) this.dataset[name.slice(5)] = value;
    },
    removeAttribute(name) { delete this.attributes[name]; },
    addEventListener(name, handler) { this.handlers[name] = handler; },
    focus() { document.activeElement = this; },
    click() { return this.handlers.click?.({button: 0, preventDefault() {}}); },
    get options() { return this.querySelectorAll('option'); },
    contains(element) { return this === element || this.querySelectorAll('*').includes(element); },
    querySelectorAll(selector) {
      const descendants = this.children.flatMap(child => typeof child === 'string' ? [] : [child, ...child.querySelectorAll('*')]);
      if (selector === '*') return descendants;
      if (selector === '.graph-edge') return descendants.filter(child => child.attributes.class === 'graph-edge');
      if (selector === '[data-node]') return descendants.filter(child => child.dataset.node);
      if (selector === 'a[data-resource-key]') return descendants.filter(child => child.tagName === 'a' && child.dataset.resourceKey);
      if (selector === 'th button') return descendants.filter(child => child.tagName === 'th').flatMap(child => child.children);
      return descendants.filter(child => child.tagName === selector);
    },
  };
}

function setupResourceInspector() {
  global.document = {createElement: resourceElement};
  global.formatSessionRecency = () => '5m ago';
  global.state = {
    consoleView: 'resources', namespace: 'default', namespaceGeneration: 0, resourceListGeneration: 0, resourceGroups: [], resourceRelationships: [],
    resourceDetail: null, resourceDetailGeneration: 0, resourceDetailLogGeneration: 0,
  };
  global.elements = Object.fromEntries([
    'overviewView', 'sessionsView', 'sessionGraphView', 'sessionGraphButton', 'resourcesView', 'adminView', 'sessionSidebar',
    'overviewButton', 'sessionsButton', 'resourcesButton', 'adminButton', 'backToResources',
    'resourceKind', 'resourceTypeList', 'resourceListTitle', 'resourceListCount', 'resourceListSummary',
    'resourceSearch', 'resourceStatus', 'resourceSort', 'resourceList',
    'resourceInventoryPanel', 'resourceDiagramPanel', 'resourceDiagram', 'resourceInventoryTab', 'resourceDiagramTab', 'resourceRelationshipFocus',
    'graphTypeOptions', 'graphTypeCount',
    'resourceDetailTitle', 'resourceDetailSubtitle', 'resourceDetailTabs', 'resourceDetailSummaryTab',
    'resourceDetailRelationshipsTab', 'resourceDetailLogsTab', 'resourceDetailManifestTab',
    'resourceDetailSummaryPanel', 'resourceDetailRelationshipsPanel', 'resourceDetailLogsPanel',
    'resourceDetailManifestPanel', 'resourceDetailSummary', 'resourceDetailMessage', 'resourceDetailRelationships',
    'refreshResourceLogs', 'resourceDetailLogs', 'resourceDetailYAML', 'resourceDetailPanel',
    'taskSpawnerRunForm', 'taskSpawnerRunValues', 'taskSpawnerRunError', 'taskSpawnerRunButton',
    'taskSpawnerLifecycle', 'taskSpawnerLifecycleButton', 'taskSpawnerLifecycleStatus', 'taskSpawnerLifecycleError',
  ].map(name => [name, resourceElement()]));
  elements.resourceDetailTabs.append(elements.resourceDetailSummaryTab, elements.resourceDetailRelationshipsTab, elements.resourceDetailLogsTab, elements.resourceDetailManifestTab);
  elements.resourceDetailPanel.append(elements.resourceDetailTitle, elements.resourceDetailTabs, elements.resourceDetailRelationships, elements.refreshResourceLogs);
  elements.resourceSort.value = 'created-desc';
  elements.resourceDiagramPanel.hidden = true;
}

function testSessionGraphRates({sessionGraphRates}) {
  const now = Date.parse('2026-04-02T02:00:00Z');
  const createdAt = '2026-04-02T00:00:00Z';
  const busy = {createdAt, lastActivityAt: '2026-04-02T01:59:00Z', usage: {costUSD: '2.5', inputTokens: 100, outputTokens: 50}};
  const small = {createdAt, usage: {costUSD: '0.625'}};
  const zero = {createdAt, usage: {costUSD: '0', inputTokens: 0, outputTokens: 0}};
  const tiny = {createdAt, usage: {costUSD: '0.00000012'}};
  const invalid = [undefined, 'invalid', '2026-04-02T02:00:00Z', '2026-04-03T00:00:00Z'].map(createdAt => ({createdAt}));
  const usd = sessionGraphRates([busy, small, zero, tiny, ...invalid], now);
  assert.equal(usd.unit, 'USD/hour');
  assert.equal(usd.nodes.get(busy).label, '1.25 USD/hour');
  assert.equal(usd.nodes.get(zero).label, '0 USD/hour');
  assert.equal(usd.nodes.get(tiny).label, '0.00000006 USD/hour');
  const large = {createdAt, usage: {costUSD: '36000'}};
  assert.equal(sessionGraphRates([large], now).nodes.get(large).label, '18,000 USD/hour');
  const area = session => usd.nodes.get(session).diameter ** 2;
  assert.ok(Math.abs((area(small) - area(zero)) / (area(busy) - area(zero)) - 0.25) < 1e-8);
  for (const session of invalid) assert.equal(usd.nodes.get(session).label, 'Rate unavailable');

  const missing = {createdAt, usage: {inputTokens: 0}};
  const tokens = sessionGraphRates([busy, zero, missing, small], now);
  assert.equal(tokens.unit, 'tokens/hour');
  assert.equal(tokens.nodes.get(busy).label, '75 tokens/hour');
  assert.equal(tokens.nodes.get(zero).label, '0 tokens/hour');
  for (const session of [small, missing]) assert.equal(tokens.nodes.get(session).label, 'Rate unavailable');

  for (const [rate, expected] of [
    [0.5, '0.5'], [999.5, '1K'], [1234, '1.23K'], [999499, '999K'], [999500, '1M'],
    [18560000, '18.6M'], [2500000000, '2.5B'], [1000000000000, '1T'],
  ]) {
    const session = {createdAt, usage: {inputTokens: rate * 2, outputTokens: 0}};
    assert.equal(sessionGraphRates([session], now).nodes.get(session).label, `${expected} tokens/hour`);
  }
}

async function testSessionGraph() {
  global.document = {...resourceElement(), createElement: resourceElement, createElementNS: (_, tag) => resourceElement(tag)};
  const elements = Object.fromEntries([
    'sessionGraph', 'sessionGraphTeam', 'sessionGraphCurrent', 'sessionGraphClear', 'sessionGraphCount',
    'sessionGraphContent', 'sessionGraphZoom', 'sessionGraphDetails', 'sessionGraphEmpty',
    'sessionGraphRates', 'sessionGraphRefresh', 'sessionGraphCoverage', 'sessionGraphFlowKey',
  ].map(name => [name, resourceElement()]));
  const session = (name, managerUID, fields) => ({
    namespace: 'demo', name, uid: name + '-id', managerUID, phase: 'Ready', active: false, provider: 'codex',
    createdAt: '2025-01-01T00:00:00Z', ...fields,
  });
  const manager = session('parent', undefined, {displayName: 'Manager'});
  const worker = session('worker', manager.uid, {active: true, usage: {costUSD: '0.000000123', inputTokens: 0}});
  const child = session('child', worker.uid, {
    createdAt: '2025-01-01T00:30:00Z',
    active: true, waitingForInput: true, usage: {costUSD: '0', outputTokens: 0},
    pullRequest: {url: 'https://github.com/example/demo/pull/12', state: 'Open'},
  });
  const failed = session('failed', manager.uid, {lastNotification: {type: 'TurnFailed'}});
  const suspended = session('suspended', manager.uid, {phase: 'Suspended', lastNotification: {type: 'TurnFailed'}});
  const idle = session('idle', manager.uid, {usage: {inputTokens: 16000000, outputTokens: 2000000}});
  const b = session('b', 'c-id'), valid = session('valid', b.uid);
  const sessions = [manager, worker, child, failed, suspended, idle, session('other'),
    session('unrelated', 'parent', {section: 'Manager', pullRequest: {url: 'https://git.example/tools/demo/pull/12', state: 'Merged'}}),
    session('missing', ' parent-id'), session('self', 'self-id'), session('a', 'b-id'),
    b, session('c', 'a-id'), valid, session('no-uid', '', {uid: undefined}),
    session('outside', manager.uid, {namespace: 'another'})];
  const state = {sessions, namespace: 'demo', namespaceGeneration: 1, selected: manager, consoleView: 'sessionGraph'};
  const actions = [];
  const artifactRequests = [];
  let now = Date.parse('2025-01-01T01:00:00Z');
  const context = vm.createContext({
    URL, window: {location: {origin: 'https://console.example'}}, document,
    state, elements, addOption, sessionPagePath, dagre, graphSVG, AbortController, setTimeout, clearTimeout,
    Date: class extends Date { static now() { return now; } },
    requiredElement: () => resourceElement(),
    ResizeObserver: class { observe() {} },
    selectSession: (target, resume, options) => actions.push([target, resume, options.subsessionID]),
    openArtifactDialog: target => artifactRequests.push(target),
    setConsoleView: view => actions.push(view),
  });
  for (const [start, end] of [
    ['function sessionKey', 'function selectedSubsession'],
    ['function artifactEndpoint', 'let artifactHeader'],
    ['function hasUnreadCompletion', 'function syncCompletionReads'],
    ['function formatSessionRuntimeTokens', 'function sessionRuntimeStatusText'],
    ['function providerLabel', 'function clearSessionSearch'],
  ]) vm.runInContext(applicationSlice(start, end), context);
  testSessionGraphRates(context);
  const graph = elements.sessionGraph;
  graph.clientWidth = 1000;
  graph.clientHeight = 600;
  graph.append(elements.sessionGraphContent);
  const names = () => graph.querySelectorAll('strong').map(title => title.textContent).sort();
  const links = () => elements.sessionGraphDetails.querySelectorAll('a');
  const node = session => graph.querySelectorAll('foreignObject').find(object => object.children[0].dataset.node === context.sessionViewKey(session));
  const inspect = session => node(session).children[0].click();
  context.bindSessionGraph();
  const workers = Array.from({length: 13}, (_, index) => session(`worker-${index}`, manager.uid, {pullRequest: child.pullRequest}));
  const detached = session('detached');
  const peer = session('alpha');
  state.sessions = [manager, ...workers, detached, peer];
  context.renderSessionGraph();
  assert.equal(elements.sessionGraphZoom.textContent, '88%');
  function assertInView(target) {
    const [, panY, scale] = elements.sessionGraphContent.attributes.transform.match(/-?[\d.]+/g).map(Number);
    const box = node(target).attributes;
    const team = elements.sessionGraphContent.children.find(group => group.contains(node(target)));
    const [, teamY] = team.attributes.transform.match(/-?[\d.]+/g).map(Number);
    const top = (teamY + Number(box.y)) * scale + panY;
    assert.ok(top >= 0 && top + box.height * scale <= graph.clientHeight);
  }
  assertInView(manager);
  assertInView(detached);
  assert.ok(workers.every(worker => +node(worker).attributes.x > +node(manager).attributes.x));
  context.fetch = async () => ({ok: true, json: () => ({
    uids: [peer.uid, workers[0].uid],
    pairs: [{sender: peer.uid, recipient: workers[0].uid, count: 5}],
  })});
  await context.refreshSessionFlows();
  assert.equal(elements.sessionGraphRefresh.hidden, false);
  assert.equal(graph.querySelectorAll('text').length, 1);
  assertInView(manager);
  assertInView(detached);
  const peers = Array.from({length: 7}, (_, index) => session(`peer-${index}`));
  state.sessions = [manager, ...workers.slice(0, 5), ...peers];
  context.fetch = async () => ({ok: true, json: () => ({
    uids: peers.map(item => item.uid),
    pairs: peers.slice(1).map(item => ({sender: peers[0].uid, recipient: item.uid, count: 2})),
  })});
  await elements.sessionGraphRefresh.click();
  assert.equal(graph.querySelectorAll('text').length, 6);
  assertInView(manager);
  graph.handlers.keydown({key: '0', preventDefault() {}});
  assert.ok(parseInt(elements.sessionGraphZoom.textContent) < 88);
  state.sessions = sessions;
  context.renderSessionGraph();
  assert.match(elements.sessionGraphRates.textContent, /tokens\/hour since creation/);
  assert.deepEqual(names(), ['Manager', 'worker', 'child', 'failed', 'suspended', 'idle', 'b', 'valid',
    'other', 'unrelated', 'missing', 'self', 'a', 'c', 'no-uid'].sort());
  assert.deepEqual(elements.sessionGraphTeam.options.map(option => option.textContent).sort(),
    ['All Sessions', 'Manager (parent)', 'worker', 'b'].sort());
  const edges = graph.querySelectorAll('path').filter(node => node.attributes['data-source']);
  assert.deepEqual(edges.map(edge => [edge.attributes['data-source'], edge.attributes['data-target']]).sort(),
    [[manager, worker], [manager, failed], [manager, suspended], [manager, idle], [worker, child], [b, valid]]
      .map(pair => pair.map(context.sessionViewKey)).sort());
  assert.equal(elements.sessionGraphCount.textContent, '15 of 15 Sessions · 1 active · 1 waiting · 2 failed');
  assert.deepEqual(graph.querySelectorAll('a').map(a => a.children.map(part => part.textContent || part).join('')).sort(),
    ['example/demo#12', 'tools/demo#12']);
  assert.ok(+node(manager).attributes.x < +node(worker).attributes.x && +node(worker).attributes.x < +node(child).attributes.x);
  const [button, pr] = node(child).children;
  assert.equal(button.tagName, 'button');
  assert.equal(pr.tagName, 'a');
  assert.equal(pr.href, child.pullRequest.url);
  assert.equal(pr.target, '_blank');
  assert.equal(pr.rel, 'noopener noreferrer');
  assert.equal(pr.draggable, false);
  assert.equal(pr.dataset.state, 'open');
  assert.equal(pr.attributes['aria-label'], 'example/demo PR #12 · Open for child');
  pr.handlers.click({detail: 1, preventDefault: assert.fail});
  assert.equal(node(manager).children[0].attributes['aria-pressed'], 'true');
  const idleButton = node(idle).children[0];
  assert.equal(idleButton.children.at(-1).textContent, '18M tokens/hour');
  assert.match(idleButton.attributes['aria-label'], /, 18M tokens\/hour,/);
  assert.match(idleButton.title, /\n18M tokens\/hour\nTokens 16,000,000 in \/ 2,000,000 out · Cost —/);
  const linkedHeight = +node(child).attributes.height;
  const originalPR = child.pullRequest;
  pr.focus();
  child.pullRequest = {
    url: 'https://git.example/another-owner/a-very-long-repository-name/pull/8132?view=1',
    state: 'Queued', checks: {state: 'Success', completed: 2, total: 2},
  };
  context.renderSessionGraph();
  assert.equal(document.activeElement, node(child).children[1]);
  assert.equal(document.activeElement.href, child.pullRequest.url);
  assert.equal(document.activeElement.dataset.state, 'queued');
  assert.equal(document.activeElement.attributes['aria-label'], 'another-owner/a-very-long-repository-name PR #8132 · Queued · Checks passed for child');
  assert.equal(document.activeElement.children.at(-1).textContent, '#8132');
  child.pullRequest = undefined;
  context.renderSessionGraph();
  assert.equal(document.activeElement, node(child).children[0]);
  assert.ok(+node(child).attributes.height < linkedHeight);
  for (const url of ['', 'javascript:alert(1)', 'broken', '/a/b/pull/3', 'https://example.org/a/b/issues/3', 'https://example.org/a/b/pull/0']) {
    child.pullRequest = {url, state: 'Open'};
    context.renderSessionGraph();
    inspect(child);
    assert.equal(node(child).children.length, 1);
    assert.deepEqual(links().map(a => a.textContent), ['Open chat']);
  }
  child.pullRequest = originalPR;
  graph.clientWidth = 360;
  context.renderSessionGraph();
  assert.ok(+node(manager).attributes.x < +node(worker).attributes.x && +node(worker).attributes.x < +node(child).attributes.x);
  assert.ok(+node(worker).attributes.width < 192);
  assert.equal(node(child).children[1].href, originalPR.url);
  graph.clientWidth = 1000;
  context.renderSessionGraph();
  for (const [target, expected] of [
    [manager, 'Tokens — in / — out · Cost —'], [worker, 'Tokens 0 in / — out · Cost $0.000000123'],
    [child, 'Tokens — in / 0 out · Cost $0'],
    [idle, 'Codex · Idle · Created 1 hour ago · 18M tokens/hour'],
    [idle, 'Tokens 16,000,000 in / 2,000,000 out · Cost —'],
    [suspended, 'Codex · Last turn failed · Suspended · Created 1 hour ago · Rate unavailable'],
  ]) {
    inspect(target);
    assert.ok(elements.sessionGraphDetails.querySelectorAll('div').some(item => item.textContent === expected), expected);
  }
  const artifactButton = () => elements.sessionGraphDetails.querySelectorAll('button')[0];
  assert.equal(artifactButton(), undefined);
  state.artifactNamespace = 'demo';
  inspect(sessions.find(item => item.name === 'no-uid'));
  assert.equal(artifactButton(), undefined);
  inspect(suspended);
  artifactButton().focus();
  inspect(suspended);
  assert.equal(document.activeElement, artifactButton());
  assert.equal(artifactButton().attributes['aria-label'], 'Artifacts for suspended');
  assert.deepEqual(artifactRequests, []);
  artifactButton().click();
  assert.deepEqual(artifactRequests, [suspended]);
  assert.equal(state.selected, manager);
  assert.deepEqual(actions, []);
  elements.sessionGraphCurrent.checked = true;
  context.renderSessionGraph();
  assert.deepEqual(names(), ['Manager', 'child', 'failed', 'suspended', 'worker']);
  elements.sessionGraphTeam.value = context.sessionViewKey(worker);
  context.renderSessionGraph();
  assert.deepEqual(names(), ['child', 'worker']);
  assert.match(elements.sessionGraphRates.textContent, /USD\/hour since creation/);
  inspect(child);
  const original = elements.sessionGraphContent.attributes.transform;
  graph.getBoundingClientRect = () => ({left: 0, top: 0});
  graph.setPointerCapture = id => assert.equal(id, 1);
  const pointer = {pointerId: 1, button: 0, target: {closest: () => null}, clientX: 40, clientY: 20};
  graph.handlers.pointerdown(pointer);
  graph.handlers.pointermove({...pointer, clientX: 92});
  document.handlers.lostpointercapture(pointer);
  const link = node(child).children[1];
  let prevented = false;
  link.handlers.click({detail: 1, preventDefault() { prevented = true; }});
  assert.ok(prevented, 'Dragging must not follow the link');
  link.handlers.click({detail: 0, preventDefault: assert.fail});
  const moved = elements.sessionGraphContent.attributes.transform;
  assert.notEqual(moved, original);
  graph.handlers.pointermove({...pointer, clientX: 180});
  assert.equal(elements.sessionGraphContent.attributes.transform, moved);
  graph.handlers.keydown({key: 'ArrowRight', preventDefault() {}});
  assert.notEqual(elements.sessionGraphContent.attributes.transform, moved);
  graph.handlers.keydown({key: '+', preventDefault() {}});
  assert.equal(elements.sessionGraphZoom.textContent, '125%');
  const zoomed = elements.sessionGraphContent.attributes.transform;
  const chat = links().find(link => link.href === '/namespaces/demo/sessions/child');
  chat.focus();
  worker.active = false;
  context.renderSessionGraph();
  assert.equal(context.document.activeElement.href, chat.href);
  assert.equal(elements.sessionGraphContent.attributes.transform, zoomed);
  graph.querySelectorAll('button')[0].focus();
  const focused = document.activeElement.dataset.node;
  document.createElement = tag => {
    const element = resourceElement(tag);
    if (tag === 'button') {
      element.getBoundingClientRect = () => ({left: -200, top: -300, width: 192, height: 104});
      element.focus = () => {
        document.activeElement = element;
        graph.handlers.focusin({target: element});
      };
    }
    return element;
  };
  graph.clientHeight = 520;
  worker.active = true;
  context.renderSessionGraph();
  assert.equal(document.activeElement.dataset.node, focused);
  assert.equal(elements.sessionGraphContent.attributes.transform, zoomed);
  graph.clientHeight = 600;
  graph.handlers.keydown({key: '0', preventDefault() {}});
  assert.equal(elements.sessionGraphContent.attributes.transform, original);
  assert.equal(links().find(link => link.textContent === 'PR #12 · Open').href, child.pullRequest.url);
  const counts = {
    uids: [manager.uid, worker.uid, child.uid, 'outside-id'],
    pairs: [
      {sender: worker.uid, recipient: child.uid, count: 7},
      {sender: child.uid, recipient: worker.uid, count: 2},
      {sender: 'outside-id', recipient: child.uid, count: 12},
    ],
  };
  let requests = 0;
  context.fetch = async (url, options) => {
    requests++;
    assert.equal(url, '/api/session-message-counts/demo');
    assert.equal(options.cache, 'no-store');
    return {ok: true, json: () => counts};
  };
  const flows = () => graph.querySelectorAll('path').filter(path => path.attributes.class === 'session-flow');
  await elements.sessionGraphRefresh.click();
  assert.equal(elements.sessionGraphContent.attributes.transform, original);
  assert.deepEqual(flows().map(path => [path.dataset.source, path.dataset.target, path.attributes['marker-end']]).sort(),
    [[worker, child], [child, worker]].map(([a, b]) => [context.sessionViewKey(a), context.sessionViewKey(b), 'url(#flow-arrow)']).sort());
  for (const path of flows()) {
    const coordinates = path.attributes.d.match(/-?[\d.]+/g).map(Number);
    assert.equal(coordinates.at(-2) > coordinates[0], path.dataset.source === context.sessionViewKey(worker));
  }
  assert.deepEqual(graph.querySelectorAll('text').map(label => label.attributes['aria-label']).sort(),
    ['child to worker: 2 retained Agora deliveries, 4 per hour on average',
      'worker to child: 7 retained Agora deliveries, 14 per hour on average']);
  const width = sender => Number(flows().find(path => path.dataset.source === context.sessionViewKey(sender)).attributes['stroke-width']);
  assert.ok(width(worker) > width(child) && width(child) > 0);
  assert.equal(width(worker), 6, 'Only visible pairs set the maximum width');
  assert.equal(elements.sessionGraphFlowKey.hidden, false);
  const labels = () => graph.querySelectorAll('tspan').map(label => label.textContent).sort();
  assert.deepEqual(labels(), ['14/h', '4/h']);
  now += 30 * 60000;
  context.renderSessionGraph();
  assert.deepEqual(labels(), ['14/h', '4/h'], 'List refreshes keep the snapshot time');
  assert.match(elements.sessionGraphCoverage.textContent, /9 retained deliveries/);
  assert.equal(graph.querySelectorAll('path').filter(path => path.attributes.class === 'session-edge').length, 1);
  child.managerUID = undefined;
  context.renderSessionGraph();
  assert.equal(elements.sessionGraphTeam.value, '');
  graph.handlers.keydown({key: '+', preventDefault() {}});
  const allZoomed = elements.sessionGraphContent.attributes.transform;
  child.managerUID = worker.uid;
  context.renderSessionGraph();
  assert.equal(elements.sessionGraphContent.attributes.transform, allZoomed);
  assert.match(elements.sessionGraphCoverage.textContent, /Partial coverage \(3\/5 Sessions\)/);
  inspect(manager);
  assert.match(elements.sessionGraphDetails.querySelectorAll('div').at(-1).textContent, /0 sent · 0 received/);
  inspect(failed);
  assert.equal(elements.sessionGraphDetails.querySelectorAll('div').at(-1).textContent, 'Agora counts unavailable');
  assert.equal(requests, 1);
  const refreshCounts = elements.sessionGraphRefresh;
  await refreshCounts.click();
  assert.deepEqual(labels(), ['2/h', '7/h']);
  for (const createdAt of [undefined, 'invalid', '2025-01-01T01:30:00Z', '2025-01-02T00:00:00Z']) {
    child.createdAt = createdAt;
    context.renderSessionGraph();
    assert.deepEqual(labels(), ['—/h', '—/h']);
    assert.deepEqual(graph.querySelectorAll('text').map(label => label.textContent).sort(), ['2', '7']);
    assert.ok(width(worker) > 0 && Number.isFinite(width(worker)));
  }
  for (const response of [{ok: false, status: 403}, {ok: false, status: 404}, {ok: true, json: () => ({uids: [], pairs: []})},
    {ok: true, json: () => ({uids: [worker.uid], pairs: counts.pairs})}]) {
    context.fetch = async () => response;
    await refreshCounts.click();
    assert.equal(flows().length, 0);
    assert.equal(elements.sessionGraphFlowKey.hidden, true);
    assert.match(elements.sessionGraphCoverage.textContent, /unavailable/);
    assert.ok(node(child));
    assert.equal(refreshCounts.disabled, false);
  }
  context.fetch = async () => ({ok: false, status: 429});
  await refreshCounts.click();
  assert.match(elements.sessionGraphCoverage.textContent, /Agora busy/);
  state.sessionSearch = {matches: new Map([[context.sessionViewKey(child), [{id: ''}]]]), pending: false};
  context.renderSessionGraph();
  assert.deepEqual(names(), ['child']);
  assert.equal(elements.sessionGraphTeam.value, '');
  assert.equal(state.selected, manager);
  assert.deepEqual(actions, []);
  links().find(link => link.textContent === 'Open chat').click();
  assert.deepEqual(actions, [[child, true, ''], 'sessions']);
}

function testNamespaceMapScope() {
  setupResourceInspector();
  const scope = elements.resourceRelationshipFocus;
  const tasks = {resource: 'tasks', kind: 'Task', items: [{name: 'build'}, {name: 'review'}]};
  state.resourceGroups = [{name: 'Workloads', resources: [tasks]}];
  renderResourceRelationshipFocusOptions();
  assert.deepEqual(scope.options.map(option => option.value), ['', 'tasks/build', 'tasks/review']);
  assert.equal(scope.options[0].textContent, 'Entire namespace');
  assert.equal(scope.value, '');
  assert.equal(scope.disabled, false);
  scope.value = 'tasks/build';
  renderResourceRelationshipFocusOptions();
  assert.equal(scope.value, 'tasks/build');
  tasks.items.shift();
  renderResourceRelationshipFocusOptions();
  assert.equal(scope.value, '');
  tasks.items = [];
  renderResourceRelationshipFocusOptions();
  assert.equal(scope.disabled, true);
}

function testGraphTypeFilter() {
  setupResourceInspector();
  document.createElementNS = (_, name) => resourceElement(name);
  const task = {resource: 'tasks', kind: 'Task', name: 'build'};
  const record = {resource: 'taskrecords', kind: 'TaskRecord', name: 'result'};
  state.resourceGroups = [{name: 'Workloads', resources: [task, record].map(ref => ({
    resource: ref.resource, kind: ref.kind, items: [{name: ref.name, namespace: 'default'}],
  }))}];
  state.resourceRelationships = [{source: task, target: record, relationship: 'recorded as'}];
  renderGraphTypeOptions();
  renderResourceRelationshipFocusOptions();
  const [taskInput, recordInput] = elements.graphTypeOptions.querySelectorAll('input');
  assert.equal(taskInput.checked, true);
  assert.equal(recordInput.checked, false);
  assert.equal(elements.graphTypeCount.textContent, '1 of 2');
  assert.deepEqual(namespaceGraph().nodes(), ['tasks/build']);
  assert.equal(namespaceGraph().edgeCount(), 0);
  assert.deepEqual(elements.resourceRelationshipFocus.options.map(o => o.value), ['', 'tasks/build']);

  setGraphTypes(['taskrecords'], true);
  assert.equal(recordInput.checked, true);
  assert.equal(namespaceGraph().edgeCount(), 1);
  elements.resourceRelationshipFocus.value = 'tasks/build';
  setGraphTypes(['taskrecords'], false);
  assert.equal(elements.resourceRelationshipFocus.value, 'tasks/build');
  assert.equal(elements.resourceDiagram.querySelectorAll('div').some(node => node.textContent === 'No outgoing relationships'), true);
  setGraphTypes(['tasks'], false);
  assert.equal(elements.resourceRelationshipFocus.value, '');
  assert.equal(elements.resourceDiagram.children[0].textContent, 'No resources match the selected types.');
  assert.equal(elements.graphTypeCount.textContent, '0 of 2');
  setGraphTypes(['tasks', 'taskrecords'], true);
  assert.equal(elements.graphTypeCount.textContent, '2 of 2');
  setGraphTypes(['tasks'], false);
  assert.deepEqual(namespaceGraph().nodes(), ['taskrecords/result']);
  assert.equal(namespaceGraph().edgeCount(), 0);
  setGraphTypes(['tasks'], true);
  setGraphTypes(['taskrecords'], false);

  state.resourceDetail = resourceEntryForReference(record);
  showResourceDetailDiagram();
  assert.equal(elements.resourceDiagramPanel.hidden, false);
  assert.equal(elements.resourceRelationshipFocus.value, 'taskrecords/result');
  assert.equal(recordInput.checked, true);
  assert.equal(elements.graphTypeCount.textContent, '2 of 2');
  setGraphTypes(['taskrecords'], false);
}

function testNamespaceMap() {
  setupResourceInspector();
  document.createElementNS = (_, name) => resourceElement(name);
  const collection = (resource, kind, name) => ({resource, kind, items: [{name, namespace: 'default'}]});
  state.resourceGroups = [{resources: [
    collection('tasks', 'Task', 'build'), collection('workspaces', 'Workspace', 'repo'),
    collection('sessions', 'Session', 'chat'), collection('workerpools', 'WorkerPool', 'idle'),
    collection('webhookgateways', 'WebhookGateway', 'events'), collection('taskspawners', 'TaskSpawner', 'issues'),
  ]}];
  const edge = (source, target, relationship, inferred = false) => ({
    source: {resource: source[0], name: source[1]}, target: {resource: target[0], name: target[1]}, relationship, inferred,
  });
  state.resourceRelationships = [
    edge(['tasks', 'build'], ['workspaces', 'repo'], 'uses'),
    edge(['sessions', 'chat'], ['workspaces', 'repo'], 'uses'),
    edge(['webhookgateways', 'events'], ['taskspawners', 'issues'], 'routes to'),
  ];
  for (const vertical of [false, true]) {
    const map = createNamespaceMap(vertical);
    const workflows = map.querySelectorAll('svg');
    assert.equal(workflows.length, 2);
    assert.equal(map.querySelectorAll('a').length, 6);
    const workflow = workflows.find(svg => svg.querySelectorAll('foreignObject').length === 3);
    const nodes = workflow.querySelectorAll('foreignObject');
    const workspace = nodes.find(node => node.attributes['data-node'] === 'workspaces/repo');
    for (const source of nodes.filter(node => node !== workspace)) {
      const axis = vertical ? 'y' : 'x';
      assert.ok(Number(source.attributes[axis]) < Number(workspace.attributes[axis]));
    }
    const gatewayRoute = map.querySelectorAll('g').find(group => group.attributes['data-source'] === 'webhookgateways/events');
    map.handlers.pointerover({target: {closest: () => workspace}});
    assert.equal(gatewayRoute.classList.contains('graph-muted'), true);
    assert.ok(workflow.querySelectorAll('g').every(group => group.classList.contains('graph-highlight')));
    assert.ok(nodes.every(node => !node.classList.contains('graph-muted')));
    const gatewayNode = map.querySelectorAll('[data-node]').find(node => node.dataset.node === 'webhookgateways/events');
    assert.equal(gatewayNode.classList.contains('graph-muted'), true);
    map.handlers.focusin({target: {closest: () => gatewayNode}});
    assert.equal(gatewayRoute.classList.contains('graph-highlight'), true);
    assert.equal(workspace.classList.contains('graph-muted'), true);
    map.handlers.focusout({relatedTarget: null});
    assert.equal(workspace.classList.contains('graph-muted'), false);
    assert.equal(gatewayRoute.classList.contains('graph-highlight'), false);
    assert.equal(gatewayRoute.attributes['data-target'], 'taskspawners/issues');
    assert.equal(gatewayRoute.attributes['data-inferred'], 'false');
    assert.equal(gatewayRoute.querySelectorAll('text')[0].textContent, 'routes to');
    assert.equal(map.querySelectorAll('section')[0].querySelectorAll('a')[0].href, '/namespaces/default/resources/workerpools/idle');
  }
  state.resourceGroups[0].resources.push(collection('taskbudgets', 'TaskBudget', 'daily'));
  state.resourceRelationships.push(edge(['taskbudgets', 'daily'], ['tasks', 'build'], 'limits', true));
  state.resourceRelationships.push(edge(['tasks', 'build'], ['tasks', 'build'], 'depends on'));
  state.resourceRelationships.push(edge(['tasks', 'build'], ['agentconfigs', 'absent'], 'uses'));
  const map = createNamespaceMap(false);
  assert.equal(map.querySelectorAll('polyline').length, 6);
  const budgetMatch = map.querySelectorAll('g').find(group => group.attributes['data-source'] === 'taskbudgets/daily');
  assert.equal(budgetMatch.attributes['data-inferred'], 'true');
  const missing = map.querySelectorAll('foreignObject').find(node => node.attributes['data-node'] === 'agentconfigs/absent');
  assert.equal(missing.querySelectorAll('small')[0].textContent, 'Missing');
  assert.equal(missing.querySelectorAll('a').length, 0);
  state.resourceGroups = [];
  state.resourceRelationships = [];
  assert.equal(createNamespaceMap(false).textContent, 'No resources in default.');
}

function testResourceInventoryFilteringSortingAndColumns() {
  setupResourceInspector();
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [
    {namespace: 'default', name: 'zeta', phase: 'Running', createdAt: '2026-11-01T00:00:00Z'},
    {namespace: 'default', name: 'alpha', phase: 'Failed', createdAt: '2026-11-02T00:00:00Z'},
  ]};
  state.resourceGroups = [{name: 'Workloads', resources: [tasks,
    {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [{namespace: 'default', name: 'repo'}]},
  ]}];
  elements.resourceKind.value = allResourceKind;
  renderResources();
  let table = elements.resourceList.children[0];
  assert.deepEqual(table.querySelectorAll('th').map(cell => cell.textContent || cell.children[0].textContent), ['Name', 'Kind', 'Status', 'Created ↓']);
  assert.equal(table.querySelectorAll('a')[0].textContent, 'alpha');
  elements.resourceStatus.value = 'Running';
  elements.resourceSearch.value = 'zeta';
  renderResources();
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children.length, 1);
  assert.equal(elements.resourceList.querySelectorAll('a')[0].textContent, 'zeta');
  assert.equal(elements.resourceListSummary.textContent, '1 of 3 resources match your filters.');
  elements.resourceSearch.value = 'absent';
  renderResources();
  assert.equal(elements.resourceList.children[0].textContent, 'No resources match your filters. Try another search or status.');
  elements.resourceStatus.value = '';
  elements.resourceSearch.value = '';
  selectResourceKind('tasks');
  assert.equal(elements.resourceList.querySelectorAll('th').length, 3);
  elements.resourceList.querySelectorAll('th button')[0].click();
  assert.equal(elements.resourceSort.value, 'name-asc');
  assert.equal(elements.resourceList.querySelectorAll('th')[0].attributes['aria-sort'], 'ascending');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'alpha');
  elements.resourceList.querySelectorAll('th button')[0].click();
  assert.equal(elements.resourceSort.value, 'name-desc');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'zeta');
  elements.resourceList.querySelectorAll('th button')[1].click();
  assert.equal(elements.resourceSort.value, 'status-asc');
  assert.equal(elements.resourceList.querySelectorAll('th')[1].attributes['aria-sort'], 'ascending');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'alpha');
  elements.resourceList.querySelectorAll('th button')[1].click();
  assert.equal(elements.resourceSort.value, 'status-desc');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'zeta');
  elements.resourceList.querySelectorAll('th button')[2].click();
  assert.equal(elements.resourceSort.value, 'created-asc');
  assert.equal(elements.resourceList.querySelectorAll('th')[2].attributes['aria-sort'], 'ascending');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'zeta');
  elements.resourceList.querySelectorAll('th button')[2].click();
  assert.equal(elements.resourceSort.value, 'created-desc');
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].children[0].children[0].textContent, 'alpha');
  assert.deepEqual(sortResourceEntries(resourceEntries([tasks], 'tasks'), 'created-asc').map(entry => entry.item.name), ['zeta', 'alpha']);
  assert.deepEqual(sortResourceEntries(resourceEntries([tasks], 'tasks'), 'status-desc').map(entry => entry.item.name), ['zeta', 'alpha']);
  elements.resourceStatus.value = 'Failed';
  selectResourceKind('workspaces');
  assert.equal(elements.resourceStatus.value, '');
}

async function testResourceDetailsIgnoreStaleResponses() {
  setupResourceInspector();
  const manifestRequests = [];
  global.api = requestPath => {
    const request = deferred();
    manifestRequests.push({path: requestPath, ...request});
    return request.promise;
  };
  const logRequests = [];
  global.apiText = requestPath => {
    const request = deferred();
    logRequests.push({path: requestPath, ...request});
    return request.promise;
  };

  const first = openResourceDetail(
    {resource: 'tasks', kind: 'Task'},
    {namespace: 'default', name: 'first'},
  );
  const second = openResourceDetail(
    {resource: 'tasks', kind: 'Task'},
    {namespace: 'default', name: 'second'},
  );

  assert.equal(elements.resourceDetailTitle.textContent, 'Task second');
  assert.equal(elements.resourceDetailSummaryPanel.hidden, false);
  assert.equal(elements.resourceDetailLogsTab.hidden, false);
  assert.equal(logRequests[1].path, '/api/resources/tasks/default/second/logs');
  manifestRequests[1].resolve({yaml: 'name: second'});
  logRequests[1].resolve('second logs');
  await second;
  assert.equal(elements.resourceDetailYAML.textContent, 'name: second');
  assert.equal(elements.resourceDetailLogs.textContent, 'second logs');
  assert.equal(elements.refreshResourceLogs.disabled, false);

  manifestRequests[0].resolve({yaml: 'name: first'});
  logRequests[0].resolve('first logs');
  await first;
  assert.equal(elements.resourceDetailYAML.textContent, 'name: second');
  assert.equal(elements.resourceDetailLogs.textContent, 'second logs');
}

async function testTaskSpawnerRun() {
  setupResourceInspector();
  let postRequests = 0;
  let refreshed = 0;
  let toast = '';
  let creation = deferred();
  global.loadResources = async () => { refreshed++; };
  global.showToast = message => { toast = message; };
  global.apiText = async () => 'No logs yet.';
  global.api = (requestPath, options) => {
    if (!options) return Promise.resolve({yaml: 'kind: TaskSpawner'});
    postRequests++;
    assert.equal(requestPath, '/api/resources/taskspawners/team-a/daily/run');
    assert.equal(options.method, 'POST');
    assert.deepEqual(JSON.parse(options.body), {values: 'Title: Fix login'});
    return creation.promise;
  };

  await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily'});
  assert.equal(elements.taskSpawnerRunForm.hidden, false);
  assert.equal(elements.taskSpawnerRunButton.disabled, false);
  assert.equal(elements.resourceDetailLogsTab.hidden, true);
  elements.taskSpawnerRunValues.value = 'Title: Fix login';

  let prevented = false;
  const event = {preventDefault() { prevented = true; }};
  const failedRun = runTaskSpawner(event);
  await runTaskSpawner(event);
  assert.equal(prevented, true);
  assert.equal(postRequests, 1);
  assert.equal(elements.taskSpawnerRunButton.disabled, true);
  assert.equal(elements.taskSpawnerRunButton.textContent, 'Creating task…');
  creation.reject(new Error('Task creation denied'));
  await failedRun;
  assert.equal(elements.taskSpawnerRunButton.disabled, false);
  assert.equal(elements.taskSpawnerRunError.textContent, 'Task creation denied');
  assert.equal(elements.taskSpawnerRunValues.value, 'Title: Fix login');

  creation = deferred();
  const successfulRun = runTaskSpawner(event);
  assert.equal(elements.taskSpawnerRunError.textContent, '');
  creation.resolve({namespace: 'team-a', name: 'daily-manual-abcde'});
  await successfulRun;
  assert.equal(postRequests, 2);
  assert.equal(refreshed, 1);
  assert.equal(toast, 'Created Task daily-manual-abcde');
  assert.equal(elements.resourceDetailTitle.textContent, 'Task daily-manual-abcde');
  assert.equal(elements.taskSpawnerRunForm.hidden, true);
  assert.equal(elements.resourceDetailSummaryPanel.hidden, false);
  assert.equal(elements.resourceDetailLogsTab.hidden, false);
}

async function testTaskSpawnerRunIgnoresStaleResponses() {
  const creation = deferred();
  global.api = (_path, options) => options ? creation.promise : Promise.resolve({yaml: 'kind: Workspace'});
  await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily'});
  const run = runTaskSpawner({preventDefault() {}});
  await openResourceDetail({resource: 'workspaces', kind: 'Workspace'}, {namespace: 'team-a', name: 'repository'});
  creation.resolve({namespace: 'team-a', name: 'daily-manual-abcde'});
  await run;
  assert.equal(elements.resourceDetailTitle.textContent, 'Workspace repository');
  assert.equal(elements.taskSpawnerRunForm.hidden, true);
  assert.equal(elements.taskSpawnerRunError.textContent, '');
}

async function testTaskSpawnerSuspension() {
  setupResourceInspector();
  let mutation = deferred();
  let postRequests = 0;
  let refreshed = 0;
  const toasts = [];
  global.loadResources = async () => { refreshed++; };
  global.showToast = message => { toasts.push(message); };
  global.api = (requestPath, options) => {
    if (!options) return Promise.resolve({yaml: 'suspend: false', suspended: false});
    postRequests++;
    assert.equal(options.method, 'POST');
    assert.equal(requestPath, `/api/resources/taskspawners/team-a/daily/${postRequests === 3 ? 'resume' : 'suspend'}`);
    return mutation.promise;
  };
  await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily', phase: 'Suspended'});
  assert.equal(elements.taskSpawnerLifecycle.hidden, false);
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspend');
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, false);
  elements.taskSpawnerRunValues.value = 'Title: Operator request';

  const failed = toggleTaskSpawnerSuspension();
  await toggleTaskSpawnerSuspension();
  assert.equal(postRequests, 1);
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspending…');
  mutation.reject(new Error('Permission denied'));
  await failed;
  assert.equal(elements.taskSpawnerLifecycleError.textContent, 'Permission denied');
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, false);
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspend');

  mutation = deferred();
  const suspended = toggleTaskSpawnerSuspension();
  assert.equal(elements.taskSpawnerLifecycleError.textContent, '');
  mutation.resolve({yaml: 'suspend: true', suspended: true});
  await suspended;
  assert.equal(elements.resourceDetailYAML.textContent, 'suspend: true');
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Resume');
  assert.equal(elements.taskSpawnerLifecycleStatus.textContent, 'Automatic task creation is suspended.');
  assert.equal(elements.taskSpawnerRunValues.value, 'Title: Operator request');
  assert.equal(elements.taskSpawnerRunButton.disabled, false);

  mutation = deferred();
  const resumed = toggleTaskSpawnerSuspension();
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Resuming…');
  mutation.resolve({yaml: 'suspend: false', suspended: false});
  await resumed;
  assert.equal(elements.resourceDetailYAML.textContent, 'suspend: false');
  assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Suspend');
  assert.equal(elements.taskSpawnerLifecycleStatus.textContent, 'Automatic task creation is enabled.');
  assert.equal(refreshed, 2);
  assert.deepEqual(toasts, ['TaskSpawner daily suspend requested', 'TaskSpawner daily resume requested']);
}

async function testTaskSpawnerSuspensionIgnoresStaleResponses() {
  for (const fail of [false, true]) {
    const mutation = deferred();
    global.api = (requestPath, options) => options ? mutation.promise : Promise.resolve(requestPath.includes('/workspaces/')
      ? {yaml: 'kind: Workspace'} : {yaml: 'suspend: true', suspended: true});
    await openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily', phase: 'Running'});
    assert.equal(elements.taskSpawnerLifecycleButton.textContent, 'Resume');
    const pending = toggleTaskSpawnerSuspension();
    await openResourceDetail({resource: 'workspaces', kind: 'Workspace'}, {namespace: 'team-a', name: 'repository'});
    if (fail) mutation.reject(new Error('Request failed'));
    else mutation.resolve({yaml: 'suspend: false', suspended: false});
    await pending;
    assert.equal(elements.taskSpawnerLifecycle.hidden, true);
    assert.equal(elements.taskSpawnerLifecycleError.textContent, '');
    assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
    assert.equal(elements.resourceDetailTitle.textContent, 'Workspace repository');
    assert.equal(elements.resourceDetailYAML.textContent, 'kind: Workspace');
  }
}

async function testTaskSpawnerSuspensionWaitsForManifest() {
  const manifest = deferred();
  let requests = 0;
  global.api = () => { requests++; return manifest.promise; };
  const opening = openResourceDetail({resource: 'taskspawners', kind: 'TaskSpawner'}, {namespace: 'team-a', name: 'daily'});
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
  await toggleTaskSpawnerSuspension();
  assert.equal(requests, 1);
  manifest.reject(new Error('Cannot read TaskSpawner'));
  await opening;
  assert.equal(elements.taskSpawnerLifecycleButton.disabled, true);
  assert.equal(elements.resourceDetailYAML.textContent, 'Cannot read TaskSpawner');
  assert.equal(elements.taskSpawnerLifecycleStatus.textContent, 'Suspension state unavailable.');
}

async function testRefreshReportsOptionFailures() {
  let message = '';
  global.loadSessions = async () => {};
  global.loadOptions = async () => { throw new Error('options unavailable'); };
  global.loadResources = async () => {};
  global.showToast = value => { message = value; };

  await refreshConsole();

  assert.equal(message, 'options unavailable');
}

function testResourceDetailTabsSupportKeyboardNavigation() {
  let clicked = false;
  let focused = false;
  let prevented = false;
  const logsTab = {hidden: false};
  const manifestTab = {
    click() { clicked = true; },
    focus() { focused = true; },
  };
  global.elements = {
    resourceDetailSummaryTab: {hidden: false},
    resourceDetailRelationshipsTab: {hidden: false},
    resourceDetailLogsTab: logsTab,
    resourceDetailManifestTab: manifestTab,
  };

  handleResourceDetailTabKeydown({
    target: logsTab,
    key: 'ArrowRight',
    preventDefault() { prevented = true; },
  });

  assert.equal(clicked, true);
  assert.equal(focused, true);
  assert.equal(prevented, true);
  clicked = false;
  logsTab.hidden = true;
  handleResourceDetailTabKeydown({target: elements.resourceDetailRelationshipsTab, key: 'ArrowRight', preventDefault() {}});
  assert.equal(clicked, true);
}

async function testResourceInspectorSummaryRelationshipsAndClose() {
  setupResourceInspector();
  const task = {namespace: 'default', name: 'fix-login', phase: 'Failed', message: 'Command exited with status 1'};
  const workspace = {namespace: 'default', name: 'repository'};
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task]};
  state.resourceGroups = [{name: 'Resources', resources: [tasks,
    {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [workspace]},
  ]}];
  state.resourceRelationships = [{source: {resource: 'tasks', name: task.name}, target: {resource: 'workspaces', name: workspace.name}, relationship: 'uses'}];
  const pending = deferred();
  global.api = request => request.includes('/tasks/') ? pending.promise : Promise.resolve({yaml: 'kind: Workspace'});
  global.apiText = async () => 'Task logs';
  const opening = openResourceDetail(tasks, task);
  assert.equal(elements.resourceDetailPanel.hidden, false);
  assert.equal(elements.resourceDetailMessage.textContent, task.message);
  assert.deepEqual(elements.resourceDetailSummary.children.map(child => child.textContent), [
    'Kind', 'Task', 'Namespace', 'default', 'Name', 'fix-login', 'Status', 'Failed', 'Created', '—',
  ]);
  assert.equal(elements.resourceList.querySelectorAll('tbody')[0].children[0].dataset.selected, 'true');
  setResourceDetailView('relationships');
  assert.equal(elements.resourceDetailRelationshipsPanel.hidden, false);
  const related = elements.resourceDetailRelationships.querySelectorAll('button')[0];
  assert.equal(related.textContent, 'Workspace/repository · uses');
  await related.click();
  assert.equal(elements.resourceDetailTitle.textContent, 'Workspace repository');
  assert.equal(elements.resourceDetailLogsTab.hidden, true);
  assert.equal(elements.resourceDetailSummaryPanel.hidden, false);
  closeResourceDetail();
  assert.equal(elements.resourceDetailPanel.hidden, true);
  assert.equal(state.resourceDetail, null);
  assert.equal(state.resourceDetailTask, null);
  assert.equal(document.activeElement.dataset.resourceKey, 'workspaces/repository');
  pending.resolve({yaml: 'stale manifest'});
  await opening;
  assert.equal(elements.resourceDetailYAML.textContent, 'kind: Workspace');
}

async function testResourceInspectorRefresh() {
  setupResourceInspector();
  const task = {namespace: 'default', name: 'fix-login', phase: 'Running'};
  const tasks = {resource: 'tasks', kind: 'Task', label: 'Tasks', items: [task]};
  const workspace = {resource: 'workspaces', kind: 'Workspace', label: 'Workspaces', items: [{namespace: 'default', name: 'repository'}]};
  let inventory = {groups: [{name: 'Workloads', resources: [tasks, workspace]}]};
  const relationships = [{source: {resource: 'tasks', name: task.name}, target: {resource: 'workspaces', name: 'repository'}, relationship: 'uses'}];
  state.resourceRelationships = relationships;
  state.resourceGroups = inventory.groups;
  const manifest = deferred();
  const logs = deferred();
  global.api = request => request.startsWith('/api/resources?') ? Promise.resolve(inventory) : manifest.promise;
  global.apiText = () => logs.promise;
  const renderKinds = global.renderResourceKindOptions;
  const renderSummary = global.renderOverview;
  const toast = global.showToast;
  const messages = [];
  global.showToast = message => messages.push(message);
  global.renderResourceKindOptions = () => {};
  global.renderOverview = () => {};
  try {
    const opening = openResourceDetail(tasks, task);
    setResourceDetailView('relationships');
    const relatedButton = elements.resourceDetailRelationships.querySelectorAll('button')[0];
    relatedButton.focus();
    elements.resourceStatus.value = 'Running';
    inventory = {groups: [{name: 'Workloads', resources: [{...tasks, items: [{...task, phase: 'Failed', message: 'Command failed'}]}, workspace]}], relationships};
    await loadResources();
    assert.equal(elements.resourceDetailPanel.hidden, false);
    assert.equal(state.resourceDetail.item.phase, 'Failed');
    assert.equal(elements.resourceDetailMessage.textContent, 'Command failed');
    assert.equal(elements.resourceStatus.value, 'Running');
    assert.equal(elements.resourceList.children[0].textContent, 'No resources match your filters. Try another search or status.');
    assert.notEqual(document.activeElement, relatedButton);
    assert.equal(document.activeElement.dataset.relationshipKey, relatedButton.dataset.relationshipKey);
    assert.equal(elements.resourceDetailRelationships.contains(document.activeElement), true);
    const detailGeneration = state.resourceDetailGeneration;
    const logGeneration = state.resourceDetailLogGeneration;
    inventory = {groups: [{name: 'Workloads', resources: [{...tasks, items: []}]}]};
    await loadResources();
    assert.equal(elements.resourceDetailPanel.hidden, true);
    assert.equal(state.resourceDetail, null);
    assert.equal(state.resourceDetailTask, null);
    assert.equal(state.resourceDetailSpawner, null);
    assert.equal(state.resourceDetailGeneration, detailGeneration + 1);
    assert.equal(state.resourceDetailLogGeneration, logGeneration + 1);
    assert.equal(document.activeElement, elements.resourceInventoryTab);
    assert.deepEqual(messages, ['Task fix-login no longer exists']);
    manifest.resolve({yaml: 'stale manifest'});
    logs.resolve('stale logs');
    await opening;
    assert.equal(elements.resourceDetailYAML.textContent, 'Loading manifest…');
    assert.equal(elements.resourceDetailLogs.textContent, 'Loading logs…');
    state.resourceGroups = [{name: 'Workloads', resources: [tasks, workspace]}];
    await openResourceDetail(tasks, task);
    elements.resourceSearch.focus();
    await loadResources();
    assert.equal(elements.resourceDetailPanel.hidden, true);
    assert.equal(document.activeElement, elements.resourceSearch);
  } finally {
    global.renderResourceKindOptions = renderKinds;
    global.renderOverview = renderSummary;
    global.showToast = toast;
  }
}

testGraphTypeFilter();
testNamespaceMapScope();
testNamespaceMap();
testViewsWithoutNamespace();
testReturningToSessionsRefreshesCurrentRequest();
testResourceInventorySupportsAllTypesAndSearch();
testResourceTableLinks();
testResourceLocations();
testResourceInventoryFilteringSortingAndColumns();
testResourceRelationshipHelpersResolveExistingAndMissingResources();
testResourceViewTabsSupportKeyboardNavigation();
testResourceDetailsIgnoreStaleResponses()
  .then(() => testResourceInspectorRefresh())
  .then(() => testTaskSpawnerRun())
  .then(() => testTaskSpawnerRunIgnoresStaleResponses())
  .then(() => testTaskSpawnerSuspension())
  .then(() => testTaskSpawnerSuspensionIgnoresStaleResponses())
  .then(() => testTaskSpawnerSuspensionWaitsForManifest())
  .then(() => testRefreshReportsOptionFailures())
  .then(() => testResourceInspectorSummaryRelationshipsAndClose())
  .then(() => testResourceDetailTabsSupportKeyboardNavigation())
  .then(() => testSessionGraph())
  .then(() => process.stdout.write('Console resources tests passed\n'));
