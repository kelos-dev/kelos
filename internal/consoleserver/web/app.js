"use strict";
{
    function requiredElement(selector) {
        const element = document.querySelector(selector);
        if (!element)
            throw new Error(`Missing required element: ${selector}`);
        return element;
    }
    function errorMessage(cause) {
        return cause instanceof Error ? cause.message : String(cause);
    }
    function requireElements(values) {
        for (const [name, value] of Object.entries(values)) {
            if (value === null)
                throw new Error(`Missing required element: ${name}`);
        }
        return values;
    }
    const elements = requireElements({
        conversationParent: document.querySelector('#conversation-parent'),
        sharedWorkspace: document.querySelector('#shared-workspace'),
        conversationStatus: document.querySelector('#conversation-status'),
        subsessionDialogDescription: document.querySelector('#subsession-dialog-description'),
        subsessionDialog: document.querySelector('#subsession-dialog'),
        subsessionForm: document.querySelector('#subsession-form'),
        subsessionName: document.querySelector('#subsession-name'),
        subsessionError: document.querySelector('#subsession-error'),
        createSubsession: document.querySelector('#create-subsession'),
        cancelSubsession: document.querySelector('#cancel-subsession'),
        list: document.querySelector('#session-list'),
        title: document.querySelector('#session-title'),
        meta: document.querySelector('#session-meta'),
        displayNameButton: document.querySelector('#session-display-name'),
        displayNameDialog: document.querySelector('#display-name-dialog'),
        displayNameForm: document.querySelector('#display-name-form'),
        displayNameDialogDescription: document.querySelector('#display-name-dialog-description'),
        displayNameInput: document.querySelector('#session-display-name-input'),
        displayNameDialogError: document.querySelector('#display-name-dialog-error'),
        saveDisplayNameButton: document.querySelector('#save-session-display-name'),
        sessionActionsMenu: document.querySelector('#session-actions-menu'),
        sessionActionRename: document.querySelector('#session-action-rename'),
        sessionActionSection: document.querySelector('#session-action-section'),
        sessionActionNotifications: document.querySelector('#session-action-notifications'),
        sessionNotificationsLabel: document.querySelector('#session-notifications-label'),
        sessionActionArtifact: document.querySelector('#session-action-artifact'),
        sessionArtifacts: document.querySelector('#session-artifacts'),
        artifactCount: document.querySelector('#artifact-count'),
        sessionActionLifecycle: document.querySelector('#session-action-lifecycle'),
        sessionActionReset: document.querySelector('#session-action-reset'),
        sessionActionDelete: document.querySelector('#session-action-delete'),
        overviewButton: document.querySelector('#console-overview'),
        sessionsButton: document.querySelector('#console-sessions'),
        sessionGraphButton: document.querySelector('#console-session-graph'),
        sessionGraphView: document.querySelector('#session-graph-view'),
        sessionGraph: document.querySelector('#session-graph'),
        sessionGraphContent: document.querySelector('#session-graph-content'),
        sessionGraphDetails: document.querySelector('#session-graph-details'),
        sessionGraphEmpty: document.querySelector('#session-graph-empty'),
        sessionGraphZoom: document.querySelector('#session-zoom'),
        sessionGraphTeam: document.querySelector('#session-graph-team'),
        sessionGraphCount: document.querySelector('#session-graph-count'),
        sessionGraphCurrent: document.querySelector('#session-graph-current'),
        sessionGraphRates: document.querySelector('#session-graph-rates'),
        sessionGraphRefresh: document.querySelector('#session-graph-refresh'),
        sessionGraphCoverage: document.querySelector('#session-graph-coverage'),
        sessionGraphFlowKey: document.querySelector('#session-graph-flow-key'),
        sessionGraphClear: document.querySelector('#session-graph-clear'),
        sessionsAttentionCount: document.querySelector('#sessions-attention-count'),
        markCompletedRead: document.querySelector('#mark-completed-read'),
        resourcesButton: document.querySelector('#console-resources'),
        adminButton: document.querySelector('#console-admin'),
        adminView: document.querySelector('#admin-view'),
        adminCollections: document.querySelector('#admin-collections'),
        adminStatus: document.querySelector('#admin-status'),
        adminEditor: document.querySelector('#admin-editor'),
        adminEditorTitle: document.querySelector('#admin-editor-title'),
        adminEditorDescription: document.querySelector('#admin-editor-description'),
        adminEditorError: document.querySelector('#admin-editor-error'),
        adminForm: document.querySelector('#admin-form'),
        adminYAML: document.querySelector('#admin-yaml'),
        adminSave: document.querySelector('#save-admin-resource'),
        memberStatus: document.querySelector('#member-status'),
        memberList: document.querySelector('#member-list'),
        memberGroups: document.querySelector('#member-groups'),
        memberError: document.querySelector('#member-error'),
        addMember: document.querySelector('#add-member'),
        memberDialog: document.querySelector('#member-dialog'),
        memberDialogTitle: document.querySelector('#member-dialog-title'),
        memberDialogDescription: document.querySelector('#member-dialog-description'),
        memberForm: document.querySelector('#member-form'),
        memberSubject: document.querySelector('#member-subject'),
        memberSubjectLabel: document.querySelector('#member-subject-label'),
        memberRole: document.querySelector('#member-role'),
        memberHelp: document.querySelector('#member-help'),
        memberDialogError: document.querySelector('#member-dialog-error'),
        memberSave: document.querySelector('#save-member'),
        overviewView: document.querySelector('#overview-view'),
        sessionsView: document.querySelector('#sessions-view'),
        resourcesView: document.querySelector('#resources-view'),
        sessionSearchForm: document.querySelector('#session-search-form'),
        sessionSearchInput: document.querySelector('#session-search'),
        sessionSidebar: document.querySelector('#session-sidebar'),
        summaryGrid: document.querySelector('#resource-summary-grid'),
        recentResources: document.querySelector('#recent-resources'),
        resourceDiagramTab: document.querySelector('#resource-diagram-tab'),
        resourceInventoryTab: document.querySelector('#resource-inventory-tab'),
        resourceDiagramPanel: document.querySelector('#resource-diagram-panel'),
        resourceInventoryPanel: document.querySelector('#resource-inventory-panel'),
        resourceDiagram: document.querySelector('#resource-diagram'),
        graphTypeCount: document.querySelector('#graph-type-count'),
        graphTypeOptions: document.querySelector('#graph-type-options'),
        resourceRelationshipFocus: document.querySelector('#resource-relationship-focus'),
        resourceKind: document.querySelector('#resource-kind'),
        resourceTypeList: document.querySelector('#resource-type-list'),
        resourceTotalCount: document.querySelector('#resource-total-count'),
        resourceListTitle: document.querySelector('#resource-list-title'),
        resourceListCount: document.querySelector('#resource-list-count'),
        resourceListSummary: document.querySelector('#resource-list-summary'),
        resourceSearch: document.querySelector('#resource-search'),
        resourceStatus: document.querySelector('#resource-status'),
        resourceSort: document.querySelector('#resource-sort'),
        resourceList: document.querySelector('#resource-list'),
        resourceDetailPanel: document.querySelector('#resource-detail-panel'),
        backToResources: document.querySelector('#back-to-resources'),
        resourceDetailTitle: document.querySelector('#resource-detail-title'),
        resourceDetailSubtitle: document.querySelector('#resource-detail-subtitle'),
        resourceDetailTabs: document.querySelector('#resource-detail-tabs'),
        resourceDetailSummaryTab: document.querySelector('#resource-detail-summary-tab'),
        resourceDetailRelationshipsTab: document.querySelector('#resource-detail-relationships-tab'),
        resourceDetailSummaryPanel: document.querySelector('#resource-detail-summary-panel'),
        resourceDetailRelationshipsPanel: document.querySelector('#resource-detail-relationships-panel'),
        resourceDetailSummary: document.querySelector('#resource-detail-summary'),
        resourceDetailMessage: document.querySelector('#resource-detail-message'),
        resourceDetailRelationships: document.querySelector('#resource-detail-relationships'),
        resourceDetailLogsTab: document.querySelector('#resource-detail-logs-tab'),
        resourceDetailManifestTab: document.querySelector('#resource-detail-manifest-tab'),
        resourceDetailLogsPanel: document.querySelector('#resource-detail-logs-panel'),
        resourceDetailManifestPanel: document.querySelector('#resource-detail-manifest-panel'),
        refreshResourceLogs: document.querySelector('#refresh-resource-logs'),
        resourceDetailLogs: document.querySelector('#resource-detail-logs'),
        resourceDetailYAML: document.querySelector('#resource-detail-yaml'),
        taskSpawnerRunForm: document.querySelector('#taskspawner-run-form'),
        taskSpawnerRunValues: document.querySelector('#taskspawner-run-values'),
        taskSpawnerRunError: document.querySelector('#taskspawner-run-error'),
        taskSpawnerRunButton: document.querySelector('#taskspawner-run-button'),
        taskSpawnerLifecycle: document.querySelector('#taskspawner-lifecycle'),
        taskSpawnerLifecycleButton: document.querySelector('#taskspawner-lifecycle-button'),
        taskSpawnerLifecycleStatus: document.querySelector('#taskspawner-lifecycle-status'),
        taskSpawnerLifecycleError: document.querySelector('#taskspawner-lifecycle-error'),
        namespaceLabels: document.querySelectorAll('.console-namespace'),
        newSessionButton: document.querySelector('#new-session'),
        welcomeNew: document.querySelector('#welcome-new'),
        sectionSelect: document.querySelector('#session-section-select'),
        sectionCustom: document.querySelector('#session-section-custom'),
        sectionForm: document.querySelector('#session-section-form'),
        sectionChoice: document.querySelector('#session-section-choice'),
        sectionChoiceCustom: document.querySelector('#session-section-choice-custom'),
        saveSectionButton: document.querySelector('#save-session-section'),
        cancelSectionButton: document.querySelector('#cancel-session-section'),
        currentRequest: document.querySelector('#current-request'),
        currentRequestButton: document.querySelector('#current-request-button'),
        currentRequestText: document.querySelector('#current-request-text'),
        jumpToLatest: document.querySelector('#jump-to-latest'),
        messages: document.querySelector('#messages'),
        changes: document.querySelector('#changes-view'),
        changesList: document.querySelector('#changes-list'),
        changesSummary: document.querySelector('#changes-summary'),
        changesScope: document.querySelector('#changes-scope'),
        changesBaseLabel: document.querySelector('#changes-base-label'),
        changesBase: document.querySelector('#changes-base'),
        changesCount: document.querySelector('#changes-count'),
        viewTabs: document.querySelector('.view-tabs'),
        conversationTab: document.querySelector('#conversation-tab'),
        changesTab: document.querySelector('#changes-tab'),
        terminalTab: document.querySelector('#terminal-tab'),
        terminalView: document.querySelector('#terminal-view'),
        viewPicker: document.querySelector('#session-view-picker'),
        viewChoice: document.querySelector('#session-view-choice'),
        terminalChoice: document.querySelector('#terminal-view-choice'),
        welcome: document.querySelector('#welcome'),
        composerWrap: document.querySelector('.composer-wrap'),
        composer: document.querySelector('#composer'),
        input: document.querySelector('#message-input'),
        attachmentInput: document.querySelector('#attachment-input'),
        attachFiles: document.querySelector('#attach-files'),
        promptsButton: document.querySelector('#session-prompts'),
        promptsDialog: document.querySelector('#prompts-dialog'),
        promptsTitle: document.querySelector('#prompts-title'),
        promptsList: document.querySelector('#prompts-list'),
        promptsStatus: document.querySelector('#prompts-status'),
        promptsMore: document.querySelector('#prompts-more'),
        promptsClose: document.querySelector('#prompts-close'),
        pendingAttachments: document.querySelector('#pending-attachments'),
        send: document.querySelector('#send-message'),
        useSuggestion: document.querySelector('#use-suggestion'),
        composerHint: document.querySelector('#composer-hint'),
        composerHighlight: document.querySelector('#composer-highlight'),
        composerCommandHelp: document.querySelector('#composer-command-help'),
        runtimeStatus: document.querySelector('#session-runtime-status'),
        progress: document.querySelector('#session-progress'),
        progressTask: document.querySelector('#session-progress-task'),
        progressLabel: document.querySelector('#session-progress-label'),
        progressElapsed: document.querySelector('#session-progress-elapsed'),
        backgroundTasks: document.querySelector('#session-background-tasks'),
        backgroundTaskStatus: document.querySelector('#session-background-tasks-status'),
        pending: document.querySelector('#pending-message'),
        connection: document.querySelector('#connection-pill'),
        dialog: document.querySelector('#session-dialog'),
        form: document.querySelector('#session-form'),
        dialogError: document.querySelector('#dialog-error'),
        namespaceForm: document.querySelector('#namespace-form'),
        namespaceStatus: document.querySelector('#namespace-status'),
        activeNamespace: document.querySelector('#active-namespace'),
        namespace: document.querySelector('[name="namespace"]'),
        sessionSource: document.querySelector('#session-source'),
        sessionSourcePicker: document.querySelector('#session-source-picker'),
        sessionSourceStatus: document.querySelector('#session-source-status'),
        provider: document.querySelector('[name="provider"]'),
        credentialType: document.querySelector('#credential-type'),
        secretField: document.querySelector('#secret-field'),
        credentialSecret: document.querySelector('#credential-secret'),
        credentialSecretCustom: document.querySelector('#credential-secret-custom'),
        workspace: document.querySelector('#workspace-select'),
        workspaceCustom: document.querySelector('#workspace-custom'),
        agentConfig: document.querySelector('#agent-config-select'),
        addAgentConfig: document.querySelector('#add-agent-config'),
        selectedAgentConfigs: document.querySelector('#selected-agent-configs'),
        formFields: document.querySelector('#session-form-fields'),
        formMode: document.querySelector('#session-mode-form'),
        yamlMode: document.querySelector('#session-mode-yaml'),
        spawnerMode: document.querySelector('#session-mode-spawner'),
        spawnerFields: document.querySelector('#session-spawner-fields'),
        sessionSpawner: document.querySelector('#session-spawner'),
        sessionSpawnerName: document.querySelector('#session-spawner-name'),
        sessionSpawnerValues: document.querySelector('#session-spawner-values'),
        yamlPanel: document.querySelector('#session-yaml-panel'),
        yaml: document.querySelector('#session-yaml'),
        persistentVolume: document.querySelector('#volume-claim-enabled'),
        volumeClaimFields: document.querySelector('#volume-claim-fields'),
        createButton: document.querySelector('#create-session'),
        suspendButton: document.querySelector('#suspend-session'),
        resumeButton: document.querySelector('#resume-session'),
        resetButton: document.querySelector('#reset-session'),
        deleteButton: document.querySelector('#delete-session'),
        sidebar: document.querySelector('#sidebar'),
        sidebarScroll: document.querySelector('.sidebar-scroll'),
        openSidebar: document.querySelector('#open-sidebar'),
        closeSidebar: document.querySelector('#close-sidebar'),
        sidebarScrim: document.querySelector('#sidebar-scrim'),
        consoleSettings: document.querySelector('#console-settings'),
        settingsButton: document.querySelector('#console-settings-button'),
        browserAlerts: document.querySelector('#browser-alerts'),
        browserAlertsTest: document.querySelector('#browser-alerts-test'),
        browserAlertsStatus: document.querySelector('#browser-alerts-status'),
        browserAlertsDescription: document.querySelector('#browser-alerts-description'),
        toast: document.querySelector('#toast'),
    });
    const state = {
        sessions: [],
        selected: null,
        socket: null,
        socketGeneration: 0,
        reconnectTimer: null,
        connectionDeferred: false,
        reconnectDelay: 800,
        bottomScrollFrame: null,
        messagesScrollTop: 0,
        messagesScrollPaused: false,
        jumpToLatestPending: false,
        sessionViews: new Map(),
        subsessionSelections: new Map(),
        subsessions: new Map(),
        subsessionRequestID: '',
        subsessionRequestText: '',
        deletingSubsessions: new Set(),
        subsessionNotificationID: '',
        currentView: null,
        lastEventID: 0,
        assistantSegmentByTurn: new Map(),
        assistantTextByTurn: new Map(),
        tools: new Map(),
        inputs: new Map(),
        diffs: new Map(),
        fileChanges: new Map(),
        workspaceChanges: null,
        changesScope: 'uncommitted',
        changesBaseRef: '',
        changesRequestID: '',
        changesRefreshPending: false,
        pendingMessage: null,
        promptDrafts: new Map(),
        attachmentDrafts: new Map(),
        sendingMessage: false,
        promptSuggestion: '',
        activeTurn: false,
        activeTurnID: '',
        activeTurnStartedAt: 0,
        waitingForInput: false,
        interrupting: false,
        runtimeStatus: null,
        progressTimer: null,
        replayingHistory: false,
        historyCursor: '',
        historyLastEventID: 0,
        historyPageLoading: false,
        promptsRequestID: '',
        promptsCursor: '',
        promptJumpTarget: null,
        historyPageReading: false,
        historyPageCursor: '',
        historyPageEvents: [],
        historyRequestID: '',
        runtimeRecoveryActive: false,
        pinHistoryToBottom: false,
        defaultNamespace: 'default',
        namespace: '',
        namespaces: [],
        namespaceGeneration: 0,
        namespaceRefresh: null,
        sessionSearch: null,
        sessionListGeneration: 0,
        options: { credentials: [], workspaces: [], agentConfigs: [], sessions: [] },
        selectedAgentConfigs: [],
        creationMode: 'form',
        sessionSpawners: [],
        sourceGeneration: 0,
        sourceLoading: false,
        creatingSession: false,
        suspendingSession: false,
        resumingSession: false,
        consoleView: 'overview',
        adminGeneration: 0,
        memberGeneration: 0,
        memberSaving: false,
        memberInventory: null,
        memberEditing: null,
        adminEditorGeneration: 0,
        adminEditing: null,
        adminSaving: false,
        resourceGroups: [],
        resourceRelationships: [],
        resourceListGeneration: 0,
        resourceDetailGeneration: 0,
        resourceDetail: null,
        resourceDetailLogGeneration: 0,
        resourceDetailTask: null,
        resourceDetailSpawner: null,
        sourceStorageClassNamePresent: false,
        loadedSource: null,
        displayNameSaving: false,
        displayNameSession: null,
        sessionActionKey: '',
        sessionActionTrigger: null,
        notificationUpdates: new Set(),
        sectionSaving: false,
        sectionAssignments: new Set(),
        sectionOrders: new Map(),
        sidebarDrag: null,
        browserAlertsEnabled: false,
        browserAlertsPending: false,
        browserAlertsMessage: '',
        artifactNamespace: '',
        webPushPublicKey: '',
        webPushConfigurationLoaded: false,
    };
    const customOption = '__custom__';
    const maxCachedSessionViews = 5;
    const sessionHistoryItemLimit = 20;
    const sessionHistoryByteLimit = 128 * 1024;
    const sectionOrderStoragePrefix = 'kelos-session-section-order:';
    async function api(path, options = {}) {
        const response = await fetch(path, {
            ...options,
            headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
        });
        if (response.status === 401) {
            window.location.replace(consoleLoginLocation());
            throw Object.assign(new Error('Authentication required'), { status: response.status });
        }
        if (!response.ok) {
            const body = await response.json().catch(() => ({}));
            throw Object.assign(new Error(body.error || `${response.status} ${response.statusText}`), { status: response.status });
        }
        if (response.status === 204)
            return undefined;
        return response.json();
    }
    async function apiText(path) {
        const response = await fetch(path);
        if (response.status === 401) {
            window.location.replace(consoleLoginLocation());
            throw new Error('Authentication required');
        }
        const body = await response.text();
        if (!response.ok) {
            let message = `${response.status} ${response.statusText}`;
            try {
                message = JSON.parse(body).error || message;
            }
            catch (_) {
                // Keep the HTTP status when the response is not a JSON API error.
            }
            throw new Error(message);
        }
        return body;
    }
    function consoleLoginLocation() {
        const query = new URLSearchParams(window.location.search);
        if (window.location.pathname.startsWith('/namespaces/'))
            query.set('next', window.location.pathname);
        const search = query.toString();
        return `/login${search ? `?${search}` : ''}`;
    }
    let toastTimer;
    function showToast(message) {
        elements.toast.textContent = message;
        elements.toast.classList.add('show');
        window.clearTimeout(toastTimer);
        toastTimer = window.setTimeout(() => elements.toast.classList.remove('show'), 3200);
    }
    const browserAlertsStorageKey = 'kelos-console-browser-alerts';
    let browserNotificationRegistration = null;
    let browserNotificationQueue = Promise.resolve();
    let browserAlertGeneration = -1;
    const browserAlertEvents = new Map();
    let pushSubscriptionSync = Promise.resolve();
    let pushSubscriptionNamespace = '';
    let pushSubscriptionRefreshed = 0;
    let pushSubscriptionActive = false;
    function bindConsoleSettings() {
        const settings = elements.consoleSettings;
        settings.addEventListener('toggle', () => {
            if (settings.open)
                renderBrowserAlerts();
        });
        document.addEventListener('pointerdown', event => {
            if (!settings.contains(event.target))
                settings.open = false;
        });
    }
    function browserAlertSupportError() {
        if (!window.isSecureContext)
            return 'Browser alerts require HTTPS or localhost.';
        if (!window.Notification || !navigator.serviceWorker || (!state.webPushPublicKey && !navigator.locks)) {
            return 'This browser does not support notifications here. On iPhone or iPad, add the console to your Home Screen and open it there.';
        }
        return '';
    }
    function renderBrowserAlerts() {
        const unavailable = browserAlertSupportError();
        const blocked = !unavailable && Notification.permission === 'denied';
        const enabled = !unavailable && state.browserAlertsEnabled && Notification.permission === 'granted';
        elements.browserAlerts.disabled = Boolean(unavailable || blocked || state.browserAlertsPending);
        elements.browserAlerts.checked = Boolean(enabled);
        elements.browserAlertsTest.disabled = !enabled || state.browserAlertsPending;
        elements.browserAlertsStatus.textContent = unavailable || (blocked
            ? 'Allow notifications in your browser’s site settings to enable alerts.'
            : state.browserAlertsPending ? 'Preparing browser notifications…' : state.browserAlertsMessage);
        elements.browserAlertsStatus.hidden = !elements.browserAlertsStatus.textContent;
        elements.browserAlertsDescription.textContent = state.webPushPublicKey
            ? 'Notify when any Session in this namespace needs input or finishes, even when this app is closed.'
            : 'Notify when any Session in this namespace needs input or finishes while you’re away from its conversation. Keep this tab open.';
    }
    function notificationRegistration() {
        if (!browserNotificationRegistration) {
            browserNotificationRegistration = navigator.serviceWorker.register('/notifications.js').then(async (registration) => {
                if (typeof registration.showNotification !== 'function') {
                    throw new Error('This browser does not support service-worker notifications');
                }
                if (!registration.active) {
                    const worker = registration.installing || registration.waiting;
                    if (!worker)
                        throw new Error('The notification service worker did not start');
                    await new Promise((resolve, reject) => {
                        const changed = () => {
                            if (worker.state === 'activated' || worker.state === 'redundant') {
                                worker.removeEventListener('statechange', changed);
                                if (worker.state === 'activated')
                                    resolve();
                                else
                                    reject(new Error('The notification service worker could not activate'));
                            }
                        };
                        worker.addEventListener('statechange', changed);
                        changed();
                    });
                }
                return registration;
            }).catch(error => {
                browserNotificationRegistration = null;
                throw error;
            });
        }
        return browserNotificationRegistration;
    }
    function queueBrowserNotification(action, onError) {
        browserNotificationQueue = browserNotificationQueue.then(action).catch(error => {
            onError?.();
            const message = `Could not display browser notification: ${errorMessage(error)}`;
            if (state.browserAlertsMessage !== message)
                showToast(message);
            state.browserAlertsMessage = message;
            renderBrowserAlerts();
        });
        return browserNotificationQueue;
    }
    function closeBrowserNotifications() {
        if (browserAlertSupportError())
            return;
        return queueBrowserNotification(async () => {
            const registration = await navigator.serviceWorker.getRegistration('/');
            if (!registration)
                return;
            for (const notification of await registration.getNotifications())
                notification.close();
        });
    }
    function pruneBrowserNotifications(sessions) {
        if (browserAlertSupportError())
            return;
        const namespace = state.namespace;
        const current = new Map(sessions.map(session => [sessionViewKey(session), session]));
        return queueBrowserNotification(async () => {
            const registration = await navigator.serviceWorker.getRegistration('/');
            if (!registration)
                return;
            for (const notification of await registration.getNotifications()) {
                const session = notification.data?.session;
                if (session?.namespace !== namespace)
                    continue;
                const latest = current.get(sessionViewKey(session));
                if (!latest || latest.resetting || latest.lastNotification?.id !== notification.data.id)
                    notification.close();
            }
        });
    }
    function loadBrowserAlertPreference() {
        try {
            state.browserAlertsEnabled = window.localStorage.getItem(browserAlertsStorageKey) === 'true';
        }
        catch (_) {
            state.browserAlertsEnabled = false;
        }
        state.browserAlertsMessage = '';
        if (!state.browserAlertsEnabled) {
            closeBrowserNotifications();
            if (state.webPushConfigurationLoaded) {
                void removePushSubscription().catch(error => { state.browserAlertsMessage = errorMessage(error); renderBrowserAlerts(); });
            }
        }
        renderBrowserAlerts();
    }
    async function toggleBrowserAlerts() {
        if (state.browserAlertsPending || browserAlertSupportError())
            return;
        state.browserAlertsMessage = '';
        if (state.browserAlertsEnabled && Notification.permission === 'granted') {
            state.browserAlertsEnabled = false;
            await removePushSubscription().catch(error => { state.browserAlertsMessage = errorMessage(error); });
            closeBrowserNotifications();
        }
        else {
            state.browserAlertsPending = true;
            renderBrowserAlerts();
            try {
                const permission = Notification.permission === 'default'
                    ? await Notification.requestPermission()
                    : Notification.permission;
                if (permission === 'granted') {
                    await notificationRegistration();
                    state.browserAlertsEnabled = true;
                    try {
                        await syncPushSubscription(true);
                    }
                    catch (error) {
                        await removePushSubscription().catch(() => { });
                        state.browserAlertsMessage = `Could not enable background notifications: ${errorMessage(error)}`;
                        showToast(state.browserAlertsMessage);
                    }
                }
                else {
                    state.browserAlertsEnabled = false;
                    showToast(permission === 'denied'
                        ? 'Browser alerts are blocked in your browser’s site settings'
                        : 'Browser alerts were not enabled');
                }
            }
            catch (error) {
                state.browserAlertsEnabled = false;
                await removePushSubscription().catch(() => { });
                state.browserAlertsMessage = `Could not enable browser notifications: ${errorMessage(error)}`;
                showToast(state.browserAlertsMessage);
            }
            finally {
                state.browserAlertsPending = false;
            }
        }
        try {
            window.localStorage.setItem(browserAlertsStorageKey, String(state.browserAlertsEnabled));
        }
        catch (_) {
            showToast('Browser alert preference applies to this tab only because it could not be saved');
        }
        renderBrowserAlerts();
    }
    function applicationServerKey(value) {
        const decoded = window.atob(value.replace(/-/g, '+').replace(/_/g, '/'));
        return Uint8Array.from(decoded, character => character.charCodeAt(0));
    }
    function syncPushSubscription(force = false) {
        if (!state.webPushPublicKey || !state.namespace || !browserAlertsAvailable())
            return Promise.resolve();
        pushSubscriptionSync = pushSubscriptionSync.catch(() => { }).then(async () => {
            if (!browserAlertsAvailable() || !state.namespace)
                return;
            if (!force && pushSubscriptionNamespace === state.namespace && Date.now() - pushSubscriptionRefreshed < 300000)
                return;
            const namespace = state.namespace;
            let sharedNamespace = '';
            try {
                sharedNamespace = window.localStorage.getItem('kelos-console-namespace') || '';
            }
            catch (_) { }
            if (sharedNamespace && sharedNamespace !== namespace)
                return;
            const registration = await notificationRegistration();
            if (!registration.pushManager)
                throw new Error('This browser does not support background push notifications');
            let subscription = await registration.pushManager.getSubscription();
            if (!subscription)
                pushSubscriptionActive = false;
            const key = applicationServerKey(state.webPushPublicKey);
            if (subscription && subscription.options.applicationServerKey
                && !key.every((byte, index) => byte === new Uint8Array(subscription.options.applicationServerKey)[index])) {
                pushSubscriptionActive = false;
                await subscription.unsubscribe();
                subscription = null;
            }
            subscription ||= await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
            await api('/api/push-subscription', { method: 'PUT', body: JSON.stringify({ namespace, subscription: { endpoint: subscription.endpoint, keys: subscription.toJSON().keys } }) });
            pushSubscriptionNamespace = namespace;
            pushSubscriptionRefreshed = Date.now();
            pushSubscriptionActive = true;
            state.browserAlertsMessage = '';
            renderBrowserAlerts();
        });
        return pushSubscriptionSync;
    }
    async function removePushSubscription() {
        pushSubscriptionActive = false;
        await pushSubscriptionSync.catch(() => { });
        const registration = await navigator.serviceWorker?.getRegistration();
        const subscription = await registration?.pushManager?.getSubscription();
        if (!subscription)
            return;
        try {
            if (state.webPushPublicKey) {
                await api('/api/push-subscription', { method: 'DELETE', body: JSON.stringify({ subscription: { endpoint: subscription.endpoint, keys: subscription.toJSON().keys } }) });
            }
        }
        finally {
            await subscription.unsubscribe();
            pushSubscriptionNamespace = '';
            pushSubscriptionRefreshed = 0;
            pushSubscriptionActive = false;
        }
    }
    function browserAlertsAvailable() {
        return state.browserAlertsEnabled && !browserAlertSupportError() && Notification.permission === 'granted';
    }
    function viewingSession(session) {
        return document.visibilityState === 'visible' && document.hasFocus()
            && state.consoleView === 'sessions' && !elements.messages.hidden
            && state.selected && sessionViewKey(state.selected) === sessionViewKey(session);
    }
    function notifySessions(sessions) {
        const usingPush = pushSubscriptionActive && pushSubscriptionNamespace === state.namespace;
        const initial = browserAlertGeneration !== state.namespaceGeneration;
        if (initial) {
            browserAlertGeneration = state.namespaceGeneration;
            browserAlertEvents.clear();
        }
        const current = new Set(sessions.map(sessionViewKey));
        for (const key of browserAlertEvents.keys()) {
            if (current.has(key))
                continue;
            browserAlertEvents.delete(key);
            try {
                window.localStorage.removeItem(`kelos-console-notification-${key}`);
            }
            catch (_) { }
        }
        for (const session of sessions) {
            const key = sessionViewKey(session);
            const notification = session.lastNotification;
            const seen = browserAlertEvents.get(key) || new Set();
            browserAlertEvents.set(key, seen);
            if (!notification || seen.has(notification.id))
                continue;
            seen.add(notification.id);
            if (initial || session.alertsMuted || usingPush || !browserAlertsAvailable() || viewingSession(session))
                continue;
            const generation = state.namespaceGeneration;
            queueBrowserNotification(async () => {
                const registration = await notificationRegistration();
                await navigator.locks.request(`kelos-session-${key}`, async () => {
                    const storageKey = `kelos-console-notification-${key}`;
                    try {
                        if (window.localStorage.getItem(storageKey) === notification.id)
                            return;
                    }
                    catch (_) { }
                    const tag = `kelos-session-${key}`;
                    const displayed = await registration.getNotifications({ tag });
                    if (displayed.some(item => item.data?.id === notification.id))
                        return;
                    const latest = state.sessions.find(item => sessionViewKey(item) === key);
                    if (generation !== state.namespaceGeneration || !browserAlertsAvailable() || !latest || latest.alertsMuted
                        || latest.lastNotification?.id !== notification.id || viewingSession(latest))
                        return;
                    const descriptions = {
                        InputRequested: ['Input needed', 'Your Session is waiting for an answer.'],
                        TurnCompleted: ['Work completed', 'Your Session has finished its work.'],
                        TurnFailed: ['Work failed', 'Open the conversation to see the error.'],
                    };
                    const description = descriptions[notification.type];
                    if (!description || latest.resetting)
                        return;
                    const options = {
                        body: `${latest.namespace} · ${description[1]}`,
                        tag,
                        renotify: true,
                        timestamp: Date.parse(notification.eventTime),
                        data: { id: notification.id, session: { name: latest.name, namespace: latest.namespace, uid: latest.uid } },
                    };
                    await registration.showNotification(`${description[0]} · ${sessionDisplayName(latest)}`, options);
                    try {
                        window.localStorage.setItem(storageKey, notification.id);
                    }
                    catch (_) { }
                    state.browserAlertsMessage = '';
                    renderBrowserAlerts();
                });
            }, () => { seen.delete(notification.id); });
        }
    }
    function testBrowserNotification() {
        if (!browserAlertsAvailable())
            return;
        return queueBrowserNotification(async () => {
            const registration = await notificationRegistration();
            if (!browserAlertsAvailable())
                return;
            const options = {
                body: 'You will receive alerts for Sessions in the active namespace while the console is open.',
                tag: 'kelos-notification-test',
                renotify: true,
            };
            await registration.showNotification('Kelos notifications are enabled', options);
            state.browserAlertsMessage = 'Test sent. If no notification appeared, check your browser’s notifications in system settings and Focus / Do Not Disturb.';
            renderBrowserAlerts();
        });
    }
    let consoleLocationReady = false;
    let consoleNavigationID = 0;
    function resourceLocation(pathname) {
        const match = /^\/namespaces\/([a-z0-9.-]+)\/resources(?:\/([a-z]+)\/([a-z0-9.-]+))?\/?$/.exec(pathname);
        return match ? { namespace: match[1], resource: match[2], name: match[3] } : null;
    }
    function sessionLocation(pathname) {
        const match = /^\/namespaces\/([a-z0-9.-]+)\/sessions(?:\/([a-z0-9.-]+))?\/?$/.exec(pathname);
        return match ? { namespace: match[1], name: match[2] } : null;
    }
    function resourcePagePath(resource, item) {
        return `/namespaces/${encodeURIComponent(item.namespace)}/resources/${encodeURIComponent(resource)}/${encodeURIComponent(item.name)}`;
    }
    function sessionPagePath(session) {
        return `/namespaces/${encodeURIComponent(session.namespace)}/sessions/${encodeURIComponent(session.name)}`;
    }
    function updateConsoleLocation(replace = false) {
        if (!consoleLocationReady)
            return;
        if (!replace)
            consoleNavigationID += 1;
        const url = new URL(window.location.href);
        url.pathname = state.consoleView === 'resource' && state.resourceDetail
            ? resourcePagePath(state.resourceDetail.collection.resource, state.resourceDetail.item)
            : state.consoleView === 'sessions' && state.selected ? sessionPagePath(state.selected)
                : state.consoleView === 'sessionGraph' && state.namespace ? `/namespaces/${encodeURIComponent(state.namespace)}/sessions`
                    : ['resources', 'sessions'].includes(state.consoleView) && state.namespace ? `/namespaces/${encodeURIComponent(state.namespace)}/${state.consoleView}` : '/';
        if (state.consoleView === 'sessionGraph')
            url.searchParams.set('sessionView', 'graph');
        else
            url.searchParams.delete('sessionView');
        if (state.namespace)
            url.searchParams.set('namespace', state.namespace);
        else
            url.searchParams.delete('namespace');
        if (url.pathname !== '/')
            url.searchParams.delete('namespace');
        url.searchParams.delete('session');
        url.searchParams.delete('uid');
        url.searchParams.delete('next');
        if (url.href === window.location.href)
            return;
        if (replace)
            window.history.replaceState(null, '', url);
        else
            window.history.pushState(null, '', url);
    }
    async function applyConsoleLocation() {
        const navigationID = ++consoleNavigationID;
        const url = new URL(window.location.href);
        const resource = resourceLocation(url.pathname);
        const sessionRoute = sessionLocation(url.pathname);
        const namespace = sessionRoute?.namespace || resource?.namespace || url.searchParams.get('namespace');
        const name = sessionRoute ? sessionRoute.name : resource ? null : url.searchParams.get('session');
        const uid = url.searchParams.get('uid');
        try {
            await consoleReady;
            if (navigationID !== consoleNavigationID)
                return;
            consoleLocationReady = true;
            if (url.pathname !== '/' && !resource && !sessionRoute)
                throw new Error('Unknown Console page');
            if (name && !namespace)
                throw new Error('A Session link requires a namespace');
            if (namespace && namespace !== state.namespace) {
                const accessible = await loadNamespaceOptions(namespace);
                if (navigationID !== consoleNavigationID)
                    return;
                if (accessible !== namespace)
                    throw new Error(`Namespace ${namespace} is not accessible`);
                await switchNamespace(namespace, { updateLocation: false });
                if (navigationID !== consoleNavigationID)
                    return;
            }
            if (resource) {
                selectSession(null, false, { updateLocation: false });
                if (resource.name) {
                    const collection = resourceCollections().find(item => item.resource === resource.resource)
                        || { resource: resource.resource, kind: resource.resource, label: resource.resource };
                    await openResourceDetail(collection, { namespace: resource.namespace, name: resource.name }, { updateLocation: false });
                    if (navigationID !== consoleNavigationID)
                        return;
                }
                else {
                    setConsoleView('resources', { updateLocation: false });
                }
            }
            else if (name) {
                let sessions;
                do {
                    sessions = await loadSessions({ throwOnError: true, updateLocation: false });
                    if (navigationID !== consoleNavigationID)
                        return;
                } while (!sessions);
                const session = sessions.find(item => item.namespace === namespace && item.name === name && (!uid || item.uid === uid));
                if (!session)
                    throw new Error(`Session ${namespace}/${name} is no longer available`);
                selectSession(session, false, { updateLocation: false });
                setConsoleView('sessions', { updateLocation: false });
            }
            else if (url.searchParams.get('sessionView') === 'graph') {
                setConsoleView('sessionGraph', { updateLocation: false });
            }
            else {
                selectSession(null, false, { updateLocation: false });
                setConsoleView(sessionRoute ? 'sessions' : 'overview', { updateLocation: false });
            }
            updateConsoleLocation(true);
        }
        catch (error) {
            if (navigationID !== consoleNavigationID)
                return;
            selectSession(null, false, { updateLocation: false });
            setConsoleView(resource ? 'resources' : name || sessionRoute ? 'sessions' : 'overview', { updateLocation: false });
            showToast(errorMessage(error));
        }
    }
    async function openNotificationSession(target) {
        await consoleReady;
        const url = new URL(window.location.href);
        url.pathname = sessionPagePath(target);
        url.searchParams.delete('namespace');
        url.searchParams.delete('session');
        if (target.uid)
            url.searchParams.set('uid', target.uid);
        else
            url.searchParams.delete('uid');
        if (url.href !== window.location.href)
            window.history.pushState(null, '', url);
        await applyConsoleLocation();
    }
    const allResourceKind = '__all__';
    const resourceDescriptions = {
        sessions: 'Long-lived, interactive agent conversations.',
        tasks: 'Finite units of agent work and their current state.',
        taskrecords: 'Task lifecycle and usage records.',
        webhookgateways: 'Inbound webhook endpoints that route deliveries to spawners.',
        taskspawners: 'Automation that creates Tasks from schedules and events.',
        sessionspawners: 'Automation that creates Sessions from events.',
        workerpools: 'Reusable execution capacity for Tasks.',
        taskbudgets: 'Limits and usage for Task execution.',
        workspaces: 'Repository sources and workspace setup.',
        agentconfigs: 'Shared agent instructions and integrations.',
    };
    function resourceCollections() {
        return state.resourceGroups.flatMap(group => group.resources.map(resource => ({ ...resource, group: group.name })));
    }
    function setConsoleView(view, { updateLocation = true } = {}) {
        if (state.consoleView === 'sessionGraph' && view !== 'sessionGraph')
            clearSessionFlows();
        state.consoleView = ['overview', 'sessions', 'sessionGraph', 'resources', 'resource', 'admin'].includes(view) ? view : 'overview';
        if (state.consoleView === 'sessionGraph' && !sessionFlows)
            void refreshSessionFlows();
        if (state.resourceDetail && state.consoleView !== 'resource')
            closeResourceDetail(false, { updateLocation: false });
        elements.overviewView.hidden = state.consoleView !== 'overview';
        elements.sessionsView.hidden = state.consoleView !== 'sessions';
        elements.sessionGraphView.hidden = state.consoleView !== 'sessionGraph';
        elements.resourcesView.hidden = !['resources', 'resource'].includes(state.consoleView);
        elements.resourceDetailPanel.hidden = state.consoleView !== 'resource';
        elements.adminView.hidden = state.consoleView !== 'admin';
        elements.sessionSidebar.hidden = state.consoleView !== 'sessions';
        for (const [button, name] of [
            [elements.overviewButton, 'overview'],
            [elements.sessionsButton, 'sessions'],
            [elements.sessionGraphButton, 'sessionGraph'],
            [elements.resourcesButton, 'resources'],
            [elements.adminButton, 'admin'],
        ]) {
            if (name === state.consoleView || (name === 'resources' && state.consoleView === 'resource'))
                button.setAttribute('aria-current', 'page');
            else
                button.removeAttribute('aria-current');
        }
        if (updateLocation && state.consoleView === 'sessions' && !state.selected && state.sessions.length)
            selectSession(state.sessions[0]);
        if (state.consoleView === 'sessionGraph')
            renderSessionGraph();
        syncSessionArtifacts();
        if (state.consoleView === 'sessions') {
            if (state.connectionDeferred)
                connectSocket();
            resizeComposer();
            updateCurrentRequest();
        }
        if (state.consoleView === 'admin')
            void loadAdmin();
        if (updateLocation)
            updateConsoleLocation();
        updateJumpToLatest();
        setSidebarOpen(false);
        scheduleCompletionRead();
    }
    function resourceAge(createdAt) {
        return createdAt ? formatSessionRecency({ createdAt }, true) : '—';
    }
    function resourceStatus(item) {
        return item.phase || 'Configured';
    }
    function createResourceLink(collection, item) {
        const link = document.createElement('a');
        link.className = 'resource-name-button';
        link.href = resourcePagePath(collection.resource, item);
        link.textContent = item.name;
        link.dataset.resourceKey = resourceReferenceKey({ resource: collection.resource, name: item.name });
        link.setAttribute('aria-label', `Inspect ${collection.kind} ${item.namespace}/${item.name}`);
        link.addEventListener('click', event => {
            if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
                return;
            event.preventDefault();
            void openResourceDetail(collection, item);
        });
        return link;
    }
    function createResourceTable(entries, emptyMessage = state.namespace ? `No resources in ${state.namespace}.` : 'Select a namespace to view resources.', { showKind = true, sortable = false } = {}) {
        if (!entries.length) {
            const empty = document.createElement('div');
            empty.className = 'resource-empty';
            empty.textContent = emptyMessage;
            return empty;
        }
        const table = document.createElement('table');
        table.className = 'resource-table';
        const head = document.createElement('thead');
        const heading = document.createElement('tr');
        table.dataset.showKind = String(showKind);
        for (const [label, sort] of [['Name', 'name'], ...(showKind ? [['Kind', '']] : []), ['Status', 'status'], ['Created', 'created']]) {
            const cell = document.createElement('th');
            cell.scope = 'col';
            if (sortable && sort) {
                const [selected, direction] = elements.resourceSort.value.split('-');
                cell.setAttribute('aria-sort', selected === sort ? (direction === 'asc' ? 'ascending' : 'descending') : 'none');
                const button = document.createElement('button');
                button.type = 'button';
                button.textContent = label + (selected === sort ? (direction === 'asc' ? ' ↑' : ' ↓') : '');
                button.addEventListener('click', () => {
                    elements.resourceSort.value = `${sort}-${selected === sort && direction === 'asc' ? 'desc' : 'asc'}`;
                    renderResources();
                    elements.resourceList.querySelectorAll('th button')[['name', 'status', 'created'].indexOf(sort)]?.focus();
                });
                cell.append(button);
            }
            else
                cell.textContent = label;
            heading.append(cell);
        }
        head.append(heading);
        const body = document.createElement('tbody');
        for (const { collection, item } of entries) {
            const row = document.createElement('tr');
            if (item.message)
                row.title = item.message;
            row.dataset.selected = String(state.resourceDetail?.collection.resource === collection.resource && state.resourceDetail.item.name === item.name && state.resourceDetail.item.namespace === item.namespace);
            const nameCell = document.createElement('td');
            nameCell.dataset.label = 'Name';
            nameCell.append(createResourceLink(collection, item));
            if (item.message) {
                const message = document.createElement('div');
                message.className = 'resource-row-message';
                message.textContent = item.message;
                nameCell.append(message);
            }
            const kindCell = document.createElement('td');
            kindCell.className = 'resource-row-kind';
            kindCell.dataset.label = 'Kind';
            kindCell.textContent = collection.kind;
            const statusCell = document.createElement('td');
            statusCell.dataset.label = 'Status';
            const phase = document.createElement('span');
            phase.className = 'resource-row-phase';
            phase.dataset.state = resourceStatus(item).toLowerCase();
            phase.textContent = resourceStatus(item);
            statusCell.append(phase);
            const ageCell = document.createElement('td');
            ageCell.className = 'resource-row-age';
            ageCell.dataset.label = 'Created';
            ageCell.textContent = resourceAge(item.createdAt);
            row.append(nameCell, ...(showKind ? [kindCell] : []), statusCell, ageCell);
            body.append(row);
        }
        table.append(head, body);
        return table;
    }
    function renderOverview() {
        elements.summaryGrid.replaceChildren();
        const collections = resourceCollections();
        for (const collection of collections) {
            const card = document.createElement('button');
            card.className = 'resource-summary-card';
            card.type = 'button';
            const label = document.createElement('span');
            label.textContent = collection.label;
            const count = document.createElement('strong');
            count.textContent = String(collection.items.length);
            card.append(label, count);
            card.addEventListener('click', () => {
                setConsoleView('resources');
                openResourceInventory(collection.resource);
            });
            elements.summaryGrid.append(card);
        }
        if (!collections.length) {
            const loading = document.createElement('div');
            loading.className = 'resource-empty';
            loading.textContent = state.namespace ? 'Loading Kelos resources…' : 'Select a namespace to view resources.';
            elements.summaryGrid.append(loading);
        }
        const recent = collections
            .flatMap(collection => collection.items.map(item => ({ collection, item })))
            .sort((left, right) => String(right.item.createdAt).localeCompare(String(left.item.createdAt)))
            .slice(0, 10);
        elements.recentResources.replaceChildren(createResourceTable(recent));
    }
    function renderResourceKindOptions() {
        const selected = elements.resourceKind.value;
        elements.resourceKind.replaceChildren();
        const collections = resourceCollections();
        const total = collections.reduce((count, collection) => count + collection.items.length, 0);
        const allOption = document.createElement('option');
        allOption.value = allResourceKind;
        allOption.textContent = `All resources (${total})`;
        elements.resourceKind.append(allOption);
        for (const group of state.resourceGroups) {
            const optionGroup = document.createElement('optgroup');
            optionGroup.label = group.name;
            for (const collection of group.resources) {
                const option = document.createElement('option');
                option.value = collection.resource;
                option.textContent = `${collection.label} (${collection.items.length})`;
                optionGroup.append(option);
            }
            elements.resourceKind.append(optionGroup);
        }
        if (selected === allResourceKind || collections.some(collection => collection.resource === selected)) {
            elements.resourceKind.value = selected;
        }
        else {
            elements.resourceKind.value = allResourceKind;
        }
        renderResourceTypeNavigation();
        renderGraphTypeOptions();
        renderResourceRelationshipFocusOptions();
        if (!elements.resourceDiagramPanel.hidden)
            renderResourceDiagram();
    }
    function setResourceView(view) {
        const showDiagram = view !== 'inventory';
        elements.resourceDiagramPanel.hidden = !showDiagram;
        elements.resourceInventoryPanel.hidden = showDiagram;
        elements.resourceDiagramTab.setAttribute('aria-selected', String(showDiagram));
        elements.resourceDiagramTab.tabIndex = showDiagram ? 0 : -1;
        elements.resourceInventoryTab.setAttribute('aria-selected', String(!showDiagram));
        elements.resourceInventoryTab.tabIndex = showDiagram ? -1 : 0;
        if (showDiagram)
            renderResourceDiagram();
    }
    function handleResourceViewTabKeydown(event) {
        const tabs = [elements.resourceInventoryTab, elements.resourceDiagramTab];
        const current = tabs.indexOf(event.target);
        if (current < 0)
            return;
        let target;
        if (event.key === 'ArrowLeft')
            target = tabs[(current - 1 + tabs.length) % tabs.length];
        if (event.key === 'ArrowRight')
            target = tabs[(current + 1) % tabs.length];
        if (event.key === 'Home')
            target = tabs[0];
        if (event.key === 'End')
            target = tabs[tabs.length - 1];
        if (!target)
            return;
        event.preventDefault();
        target.click();
        target.focus();
    }
    function openResourceInventory(resource) {
        selectResourceKind(resource);
        setResourceView('inventory');
    }
    function resourceReferenceKey(reference) {
        return `${reference.resource}/${reference.name}`;
    }
    function resourceEntryForReference(reference) {
        const collection = resourceCollections().find(item => item.resource === reference.resource);
        const item = collection?.items.find(candidate => candidate.name === reference.name);
        if (collection && item)
            return { collection, item };
        return {
            collection: { resource: reference.resource, kind: reference.kind || reference.resource, label: reference.kind || reference.resource },
            item: { name: reference.name, namespace: state.namespace, phase: 'Missing', missing: true },
        };
    }
    const hiddenGraphTypes = new Set(['taskrecords']);
    function renderGraphTypeOptions() {
        const collections = resourceCollections();
        const options = elements.graphTypeOptions;
        const kinds = collections.map(collection => collection.resource).join(',');
        if (options.dataset.kinds !== kinds) {
            options.replaceChildren();
            for (const { resource, kind } of collections) {
                const label = document.createElement('label');
                const input = document.createElement('input');
                input.type = 'checkbox';
                input.value = resource;
                const name = document.createElement('span');
                name.textContent = kind;
                label.append(input, name);
                options.append(label);
            }
            options.dataset.kinds = kinds;
        }
        let visible = 0;
        for (const input of options.querySelectorAll('input')) {
            input.checked = !hiddenGraphTypes.has(input.value);
            if (input.checked)
                visible++;
        }
        elements.graphTypeCount.textContent = `${visible} of ${collections.length}`;
    }
    function setGraphTypes(resources, visible) {
        for (const resource of resources) {
            if (visible)
                hiddenGraphTypes.delete(resource);
            else
                hiddenGraphTypes.add(resource);
        }
        renderGraphTypeOptions();
        renderResourceRelationshipFocusOptions();
        renderResourceDiagram();
    }
    function visibleGraphRelationships() {
        return state.resourceRelationships.filter(({ source, target }) => !hiddenGraphTypes.has(source.resource) && !hiddenGraphTypes.has(target.resource));
    }
    function renderResourceRelationshipFocusOptions() {
        const selected = elements.resourceRelationshipFocus.value;
        const namespaceOption = document.createElement('option');
        namespaceOption.value = '';
        namespaceOption.textContent = 'Entire namespace';
        elements.resourceRelationshipFocus.replaceChildren(namespaceOption);
        for (const group of state.resourceGroups) {
            const optionGroup = document.createElement('optgroup');
            optionGroup.label = group.name;
            for (const collection of group.resources) {
                if (hiddenGraphTypes.has(collection.resource))
                    continue;
                for (const item of collection.items) {
                    const option = document.createElement('option');
                    option.value = resourceReferenceKey({ resource: collection.resource, name: item.name });
                    option.textContent = `${collection.kind}/${item.name}`;
                    optionGroup.append(option);
                }
            }
            if (optionGroup.children.length)
                elements.resourceRelationshipFocus.append(optionGroup);
        }
        const options = Array.from(elements.resourceRelationshipFocus.options);
        elements.resourceRelationshipFocus.value = options.some(option => option.value === selected) ? selected : '';
        elements.resourceRelationshipFocus.disabled = options.length === 1;
    }
    function focusResource(reference) {
        const key = resourceReferenceKey(reference);
        if (!Array.from(elements.resourceRelationshipFocus.options).some(option => option.value === key))
            return;
        elements.resourceRelationshipFocus.value = key;
        renderResourceDiagram();
    }
    function createResourceRelationshipNode(reference, selected = false) {
        const { collection, item } = resourceEntryForReference(reference);
        const node = document.createElement('button');
        node.className = 'resource-relationship-node';
        node.type = 'button';
        node.dataset.resource = collection.resource;
        if (selected)
            node.dataset.selected = 'true';
        const heading = document.createElement('span');
        heading.className = 'resource-relationship-node-heading';
        const kind = document.createElement('span');
        kind.textContent = collection.kind;
        const status = document.createElement('span');
        status.dataset.state = resourceStatus(item).toLowerCase();
        status.textContent = resourceStatus(item);
        heading.append(kind, status);
        const name = document.createElement('strong');
        name.textContent = item.name;
        node.append(heading, name);
        if (item.message) {
            const message = document.createElement('span');
            message.className = 'resource-relationship-node-message';
            message.textContent = item.message;
            node.append(message);
        }
        if (item.missing) {
            node.disabled = true;
            node.title = `${collection.kind} ${item.name} was not found in ${state.namespace}`;
        }
        else if (selected) {
            node.title = `Inspect ${collection.kind} ${item.name}`;
            node.addEventListener('click', () => openResourceDetail(collection, item));
        }
        else {
            node.title = `Focus ${collection.kind} ${item.name}`;
            node.addEventListener('click', () => focusResource(reference));
        }
        return node;
    }
    function createResourceRelationshipConnector(relationship) {
        const connector = document.createElement('div');
        connector.className = 'resource-relationship-connector';
        connector.dataset.inferred = String(Boolean(relationship.inferred));
        const label = document.createElement('span');
        label.textContent = relationship.relationship;
        const arrow = document.createElement('span');
        arrow.setAttribute('aria-hidden', 'true');
        arrow.textContent = '→';
        connector.append(label, arrow);
        return connector;
    }
    function createResourceRelationshipEdge(relationship, incoming) {
        const edge = document.createElement('div');
        edge.className = 'resource-relationship-edge';
        edge.dataset.direction = incoming ? 'incoming' : 'outgoing';
        const reference = incoming ? relationship.source : relationship.target;
        const node = createResourceRelationshipNode(reference);
        const connector = createResourceRelationshipConnector(relationship);
        if (incoming)
            edge.append(node, connector);
        else
            edge.append(connector, node);
        return edge;
    }
    function createResourceRelationshipColumn(title, relationships, incoming) {
        const column = document.createElement('section');
        column.className = 'resource-relationship-column';
        const heading = document.createElement('h3');
        heading.textContent = title;
        column.append(heading);
        if (!relationships.length) {
            const empty = document.createElement('div');
            empty.className = 'resource-relationship-empty';
            empty.textContent = incoming ? 'No incoming relationships' : 'No outgoing relationships';
            column.append(empty);
            return column;
        }
        const edges = document.createElement('div');
        edges.className = 'resource-relationship-edges';
        for (const relationship of relationships)
            edges.append(createResourceRelationshipEdge(relationship, incoming));
        column.append(edges);
        return column;
    }
    function resourceRelationshipsForFocus(relationships, focusKey) {
        return {
            incoming: relationships.filter(relationship => resourceReferenceKey(relationship.target) === focusKey),
            outgoing: relationships.filter(relationship => resourceReferenceKey(relationship.source) === focusKey),
        };
    }
    function namespaceGraph() {
        const graph = new dagre.graphlib.Graph({ multigraph: true });
        for (const collection of resourceCollections()) {
            if (hiddenGraphTypes.has(collection.resource))
                continue;
            for (const item of collection.items) {
                graph.setNode(resourceReferenceKey({ resource: collection.resource, name: item.name }), { collection, item });
            }
        }
        for (const edge of visibleGraphRelationships()) {
            const source = resourceReferenceKey(edge.source);
            const target = resourceReferenceKey(edge.target);
            for (const ref of [edge.source, edge.target]) {
                const key = resourceReferenceKey(ref);
                if (!graph.hasNode(key))
                    graph.setNode(key, resourceEntryForReference(ref));
            }
            graph.setEdge(source, target, edge, edge.relationship);
        }
        return graph;
    }
    function graphResourceCard({ collection, item }) {
        const card = item.missing ? document.createElement('div') : createResourceLink(collection, item);
        card.className = 'graph-resource';
        card.dataset.resource = collection.resource;
        card.title = collection.kind + '/' + item.name;
        const kind = document.createElement('span');
        kind.className = 'graph-resource-kind';
        kind.textContent = collection.kind;
        const name = document.createElement('strong');
        name.textContent = item.name;
        const status = document.createElement('small');
        status.textContent = resourceStatus(item);
        status.dataset.state = status.textContent.toLowerCase();
        card.replaceChildren(kind, name, status);
        return card;
    }
    function graphSVG(tag, attributes = {}) {
        const element = document.createElementNS('http://www.w3.org/2000/svg', tag);
        for (const [name, value] of Object.entries(attributes))
            element.setAttribute(name, String(value));
        return element;
    }
    function renderConnectedResources(graph, keys, vertical) {
        const layout = new dagre.graphlib.Graph({ multigraph: true });
        layout.setGraph({ rankdir: vertical ? 'TB' : 'LR', nodesep: vertical ? 16 : 26, ranksep: 30, marginx: 6, marginy: 10 });
        for (const key of keys) {
            layout.setNode(key, { width: vertical ? 112 : 154, height: 76 });
            for (const edge of graph.outEdges(key) || []) {
                const label = graph.edge(edge).relationship;
                layout.setEdge(edge, { width: label.length * 6.5 + 10, height: 19, labelpos: 'c' });
            }
        }
        dagre.layout(layout);
        const { width, height } = layout.graph();
        const svg = graphSVG('svg', { width, height, viewBox: `0 0 ${width} ${height}`, role: 'group', 'aria-label': 'Connected resources' });
        for (const edge of layout.edges()) {
            const { points, x, y } = layout.edge(edge);
            const relation = graph.edge(edge);
            const group = graphSVG('g', { class: 'graph-edge', 'data-source': edge.v, 'data-target': edge.w, 'data-inferred': String(Boolean(relation.inferred)) });
            const title = graphSVG('title');
            title.textContent = `${edge.v} ${relation.relationship} ${edge.w}`;
            const line = graphSVG('polyline', { points: points.map(({ x, y }) => `${x},${y}`).join(' '), 'marker-end': 'url(#namespace-arrow)' });
            const label = graphSVG('text', { x, y, 'text-anchor': 'middle', dy: '.35em' });
            label.textContent = relation.relationship;
            group.append(title, line, label);
            svg.append(group);
        }
        for (const key of layout.nodes()) {
            const { x, y, width, height } = layout.node(key);
            const node = graphSVG('foreignObject', { x: x - width / 2, y: y - height / 2, width, height, 'data-node': key });
            node.append(graphResourceCard(graph.node(key)));
            svg.append(node);
        }
        const component = document.createElement('div');
        component.className = 'graph-component';
        component.append(svg);
        return component;
    }
    function highlightNamespaceGraph(map, key) {
        const neighbors = new Set([key]);
        for (const edge of map.querySelectorAll('.graph-edge')) {
            const adjacent = edge.dataset.source === key || edge.dataset.target === key;
            if (adjacent) {
                neighbors.add(edge.dataset.source);
                neighbors.add(edge.dataset.target);
            }
            edge.classList.toggle('graph-muted', Boolean(key && !adjacent));
            edge.classList.toggle('graph-highlight', Boolean(key && adjacent));
        }
        for (const node of map.querySelectorAll('[data-node]')) {
            node.classList.toggle('graph-muted', Boolean(key && !neighbors.has(node.dataset.node)));
        }
    }
    function createNamespaceMap(vertical) {
        const graph = namespaceGraph();
        if (!graph.nodeCount()) {
            return resourceCollections().some(collection => collection.items.length)
                ? createResourceTable([], 'No resources match the selected types.')
                : createResourceTable([]);
        }
        const map = document.createElement('div');
        map.className = 'namespace-graph';
        const standalone = document.createElement('section');
        standalone.className = 'standalone-resources';
        const heading = document.createElement('h3');
        heading.textContent = 'Standalone resources';
        standalone.append(heading);
        for (const keys of dagre.graphlib.alg.components(graph)) {
            if (keys.length === 1 && !graph.nodeEdges(keys[0])?.length) {
                standalone.append(graphResourceCard(graph.node(keys[0])));
            }
            else {
                map.append(renderConnectedResources(graph, keys, vertical));
            }
        }
        if (standalone.children.length > 1)
            map.append(standalone);
        function highlight(element) {
            const key = element?.closest('[data-node]')?.dataset.node;
            const selected = state.resourceDetail;
            highlightNamespaceGraph(map, key || (selected ? resourceReferenceKey({ resource: selected.collection.resource, name: selected.item.name }) : undefined));
        }
        map.addEventListener('pointerover', event => highlight(event.target));
        map.addEventListener('pointerleave', () => highlight(document.activeElement));
        map.addEventListener('focusin', event => highlight(event.target));
        map.addEventListener('focusout', event => highlight(event.relatedTarget));
        return map;
    }
    let graphSizeObserver;
    function enableGraphSizing(map) {
        const widths = Array.from(map.querySelectorAll('.graph-component > svg'), svg => svg.width.baseVal.value);
        const widest = widths.reduce((largest, width) => Math.max(largest, width), 0);
        if (!widest)
            return;
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'graph-scale secondary-button';
        let fit;
        function update() {
            const available = map.clientWidth;
            button.hidden = widest <= available;
            const scaled = fit ?? (available >= widest * 0.72);
            map.classList.toggle('graph-fit', scaled);
            button.textContent = scaled ? 'Actual size' : 'Fit graph';
        }
        button.addEventListener('click', () => {
            fit = !map.classList.contains('graph-fit');
            update();
        });
        map.prepend(button);
        update();
        graphSizeObserver = new ResizeObserver(update);
        graphSizeObserver.observe(map);
    }
    const mobileGraphQuery = '(max-width: 800px), (max-height: 500px) and (pointer: coarse)';
    let namespaceGraphSignature = '';
    function renderResourceDiagram() {
        const focusKey = elements.resourceRelationshipFocus.value;
        if (!focusKey) {
            const vertical = window.matchMedia(mobileGraphQuery).matches;
            const signature = JSON.stringify([state.namespace, state.resourceGroups, state.resourceRelationships, [...hiddenGraphTypes], vertical]);
            if (signature === namespaceGraphSignature)
                return;
            namespaceGraphSignature = signature;
            graphSizeObserver?.disconnect();
            const key = document.activeElement?.dataset.resourceKey;
            const map = createNamespaceMap(vertical);
            elements.resourceDiagram.replaceChildren(map);
            if (map.className === 'namespace-graph')
                enableGraphSizing(map);
            if (key && !elements.resourceDiagramPanel.hidden && document.activeElement === document.body) {
                elements.resourceDiagram.querySelector(`a[data-resource-key="${CSS.escape(key)}"]`)?.focus();
            }
            return;
        }
        graphSizeObserver?.disconnect();
        namespaceGraphSignature = '';
        const { incoming, outgoing } = resourceRelationshipsForFocus(visibleGraphRelationships(), focusKey);
        const [resource, name] = focusKey.split('/', 2);
        const focusEntry = resourceEntryForReference({ resource, name });
        const center = document.createElement('section');
        center.className = 'resource-relationship-focus-node';
        const heading = document.createElement('h3');
        heading.textContent = 'Selected resource';
        center.append(heading, createResourceRelationshipNode({ resource, kind: focusEntry.collection.kind, name }, true));
        const graph = document.createElement('div');
        graph.className = 'resource-relationship-graph';
        graph.append(createResourceRelationshipColumn('Related from', incoming, true), center, createResourceRelationshipColumn('Connects to', outgoing, false));
        elements.resourceDiagram.replaceChildren(graph);
    }
    function createResourceTypeButton(resource, label, count) {
        const button = document.createElement('button');
        button.type = 'button';
        button.dataset.resource = resource;
        const name = document.createElement('span');
        name.textContent = label;
        const badge = document.createElement('span');
        badge.textContent = String(count);
        button.append(name, badge);
        button.addEventListener('click', () => selectResourceKind(resource));
        return button;
    }
    function renderResourceTypeNavigation() {
        const collections = resourceCollections();
        const total = collections.reduce((count, collection) => count + collection.items.length, 0);
        elements.resourceTotalCount.textContent = String(total);
        elements.resourceTypeList.replaceChildren(createResourceTypeButton(allResourceKind, 'All resources', total));
        for (const group of state.resourceGroups) {
            const section = document.createElement('section');
            section.className = 'resource-type-group';
            const heading = document.createElement('h3');
            heading.textContent = group.name;
            section.append(heading);
            for (const collection of group.resources) {
                section.append(createResourceTypeButton(collection.resource, collection.label, collection.items.length));
            }
            elements.resourceTypeList.append(section);
        }
    }
    function resourceEntries(collections, resource) {
        const selected = collections.find(collection => collection.resource === resource);
        const sources = selected ? [selected] : collections;
        const entries = sources.flatMap(collection => collection.items.map(item => ({ collection, item })));
        if (!selected) {
            entries.sort((left, right) => {
                const created = String(right.item.createdAt || '').localeCompare(String(left.item.createdAt || ''));
                if (created)
                    return created;
                return `${left.collection.kind}/${left.item.name}`.localeCompare(`${right.collection.kind}/${right.item.name}`);
            });
        }
        return entries;
    }
    function filterResourceEntries(entries, query) {
        const normalized = query.trim().toLowerCase();
        if (!normalized)
            return entries;
        return entries.filter(({ collection, item }) => [
            item.name,
            collection.kind,
            collection.label,
            resourceStatus(item),
            item.message,
        ].some(value => String(value || '').toLowerCase().includes(normalized)));
    }
    function selectResourceKind(resource) {
        if (elements.resourceKind.value !== resource)
            elements.resourceStatus.value = '';
        elements.resourceKind.value = resource;
        renderResources();
    }
    function sortResourceEntries(entries, sort) {
        const [field, direction] = sort.split('-');
        const value = ({ item }) => field === 'name' ? item.name : field === 'status' ? resourceStatus(item) : item.createdAt || '';
        return [...entries].sort((left, right) => {
            const compared = value(left).localeCompare(value(right));
            return (direction === 'asc' ? compared : -compared) || `${left.collection.kind}/${left.item.name}`.localeCompare(`${right.collection.kind}/${right.item.name}`);
        });
    }
    function renderResources() {
        const collections = resourceCollections();
        let resource = elements.resourceKind.value;
        let collection = collections.find(item => item.resource === resource);
        if (resource !== allResourceKind && !collection) {
            resource = allResourceKind;
            elements.resourceKind.value = resource;
        }
        const entries = resourceEntries(collections, resource);
        const selectedStatus = elements.resourceStatus.value;
        elements.resourceStatus.replaceChildren();
        addOption(elements.resourceStatus, '', 'All statuses');
        const statuses = [...new Set([...entries.map(({ item }) => resourceStatus(item)), ...(selectedStatus ? [selectedStatus] : [])])].sort();
        for (const status of statuses)
            addOption(elements.resourceStatus, status, status);
        elements.resourceStatus.value = selectedStatus;
        const status = elements.resourceStatus.value;
        const matches = filterResourceEntries(entries, elements.resourceSearch.value).filter(entry => !status || resourceStatus(entry.item) === status);
        const filteredEntries = sortResourceEntries(matches, elements.resourceSort.value);
        const query = elements.resourceSearch.value.trim();
        elements.resourceListTitle.textContent = collection?.label || 'All resources';
        elements.resourceListCount.textContent = String(entries.length);
        elements.resourceListSummary.textContent = query || status
            ? `${filteredEntries.length} of ${entries.length} resources match your filters.`
            : (collection ? resourceDescriptions[collection.resource] : undefined) || 'Every Kelos object in this namespace.';
        for (const button of elements.resourceTypeList.querySelectorAll('button')) {
            if (button.dataset.resource === resource)
                button.setAttribute('aria-current', 'true');
            else
                button.removeAttribute('aria-current');
        }
        const emptyMessage = !state.namespace ? 'Select a namespace to view resources.' : query || status
            ? 'No resources match your filters. Try another search or status.'
            : `No ${collection?.label.toLowerCase() || 'resources'} in ${state.namespace}.`;
        elements.resourceList.replaceChildren(createResourceTable(filteredEntries, emptyMessage, { showKind: !collection, sortable: true }));
    }
    function memberName(member) {
        return member.username.startsWith(state.memberInventory?.usernamePrefix || '')
            ? member.username.slice(state.memberInventory?.usernamePrefix?.length || 0) : member.username;
    }
    async function loadMembers({ preserveError = false } = {}) {
        if (!preserveError)
            elements.memberError.hidden = true;
        const namespace = state.namespace;
        const generation = ++state.memberGeneration;
        state.memberInventory = null;
        elements.memberStatus.hidden = false;
        elements.memberStatus.textContent = namespace ? 'Loading members…' : 'Select a namespace to manage members.';
        elements.addMember.hidden = true;
        elements.memberList.replaceChildren();
        elements.memberGroups.replaceChildren();
        if (!namespace)
            return;
        try {
            const inventory = await api(`/api/admin/members?namespace=${encodeURIComponent(namespace)}`);
            if (generation !== state.memberGeneration || namespace !== state.namespace)
                return;
            if (!inventory.enabled) {
                elements.memberStatus.textContent = 'Members require OIDC or GitHub sign-in. Static-token mode uses one shared identity.';
                return;
            }
            state.memberInventory = inventory;
            elements.memberStatus.hidden = true;
            elements.addMember.hidden = !inventory.roles.some(role => role.canAssign);
            renderMembers();
        }
        catch (error) {
            if (generation !== state.memberGeneration || namespace !== state.namespace)
                return;
            elements.memberStatus.textContent = `Unable to load members: ${errorMessage(error)}`;
        }
    }
    function renderMembers() {
        const inventory = state.memberInventory;
        elements.memberList.replaceChildren();
        elements.memberGroups.replaceChildren();
        if (!inventory)
            return;
        const namespace = state.namespace;
        if (!inventory.members.length) {
            const empty = document.createElement('div');
            empty.className = 'resource-empty';
            empty.textContent = `No direct members in ${namespace}. Add a member to give them access.`;
            elements.memberList.append(empty);
        }
        for (const member of inventory.members) {
            const row = document.createElement('div');
            row.className = 'admin-resource-row';
            const info = document.createElement('div');
            const name = document.createElement('div');
            name.className = 'admin-resource-name';
            name.textContent = memberName(member) + (member.username === inventory.currentUser ? ' (you)' : '');
            const source = document.createElement('div');
            source.className = 'admin-resource-status';
            const external = member.sources.filter(source => !source.managed);
            source.textContent = external.length
                ? `External access: ${external.map(source => `${source.binding} (${source.role === 'admin' ? 'Admin' : 'User'})`).join(', ')}`
                : 'Direct member';
            info.append(name, source);
            const actions = document.createElement('div');
            actions.className = 'admin-resource-actions';
            const badge = document.createElement('span');
            badge.className = 'member-role-badge';
            badge.textContent = member.role === 'admin' ? 'Admin' : 'User';
            actions.append(badge);
            if (member.canChange && inventory.roles.some(role => role.canAssign)) {
                const change = document.createElement('button');
                change.type = 'button';
                change.className = 'secondary-button';
                change.textContent = 'Change role';
                change.setAttribute('aria-label', `Change role for ${memberName(member)}`);
                change.addEventListener('click', () => openMemberDialog(member));
                actions.append(change);
            }
            if (member.canRemove) {
                const remove = document.createElement('button');
                remove.type = 'button';
                remove.className = 'secondary-button danger';
                remove.textContent = external.length ? 'Remove direct access' : 'Remove member';
                remove.setAttribute('aria-label', `Remove direct membership for ${memberName(member)}`);
                remove.addEventListener('click', () => { void removeMember(member, namespace, remove); });
                actions.append(remove);
            }
            row.append(info, actions);
            elements.memberList.append(row);
        }
        if (inventory.groups.length) {
            const title = document.createElement('h3');
            title.textContent = 'Access through groups';
            const description = document.createElement('p');
            description.textContent = 'These groups grant access in this namespace and are managed outside Console. Individual group members are not listed.';
            elements.memberGroups.append(title, description);
            for (const group of inventory.groups) {
                const row = document.createElement('p');
                row.textContent = `${group.name} · ${group.role === 'admin' ? 'Admin' : 'User'} · ${group.binding}`;
                elements.memberGroups.append(row);
            }
        }
    }
    function openMemberDialog(member = null) {
        const inventory = state.memberInventory;
        if (!inventory?.enabled || state.memberSaving || (member && !member.canChange))
            return;
        const roles = inventory.roles.filter(role => role.canAssign);
        if (!roles.length)
            return;
        state.memberEditing = { member, namespace: state.namespace };
        elements.memberDialogTitle.textContent = member ? `Change role for ${memberName(member)}` : 'Add member';
        elements.memberDialogDescription.textContent = `Membership in ${state.namespace}`;
        const github = inventory.authMode === 'github';
        elements.memberSubjectLabel.textContent = github ? 'GitHub username' : 'OIDC user ID';
        elements.memberSubject.placeholder = github ? 'GitHub login name' : 'Subject from your identity provider';
        elements.memberSubject.value = member ? memberName(member) : '';
        elements.memberSubject.disabled = Boolean(member);
        elements.memberRole.disabled = false;
        elements.memberRole.replaceChildren();
        for (const role of roles)
            addOption(elements.memberRole, role.name, role.label);
        elements.memberRole.value = member && roles.some(role => role.name === member.role) ? member.role : roles[0].name;
        elements.memberHelp.textContent = member ? 'This changes their direct role in this namespace.' : github
            ? `Enter their GitHub login name without @, exactly as shown on their GitHub profile (case-sensitive). The Console adds “${inventory.usernamePrefix}” automatically. They must be allowed to sign in to this Console.`
            : `Enter the identity provider's subject ID. The Console adds “${inventory.usernamePrefix}” automatically. Name and email lookup is not available yet.`;
        elements.memberDialogError.hidden = true;
        elements.memberSave.textContent = member ? 'Save role' : 'Add member';
        elements.memberSave.disabled = false;
        elements.memberDialog.showModal();
        (member ? elements.memberRole : elements.memberSubject).focus();
    }
    function memberPath(member, namespace) {
        return `/api/admin/members/${encodeURIComponent(namespace)}/${encodeURIComponent(member.id)}?version=${encodeURIComponent(member.version)}`;
    }
    async function saveMember() {
        const editing = state.memberEditing;
        if (!editing || state.memberSaving)
            return;
        const role = elements.memberRole.value;
        const subject = elements.memberSubject.value.trim();
        if (!state.memberInventory?.roles.some(option => option.name === role && option.canAssign) || (!editing.member && !subject))
            return;
        if (editing.member && editing.member.username === state.memberInventory.currentUser && editing.member.role === 'admin' && role === 'user' && !window.confirm(`Change your role to User in ${editing.namespace}? You may lose permission to manage members and configuration.`))
            return;
        state.memberSaving = true;
        elements.memberSave.disabled = true;
        elements.memberSubject.disabled = true;
        elements.memberRole.disabled = true;
        elements.memberDialogError.hidden = true;
        try {
            await api(editing.member ? memberPath(editing.member, editing.namespace) : `/api/admin/members?namespace=${encodeURIComponent(editing.namespace)}`, {
                method: editing.member ? 'PUT' : 'POST', body: JSON.stringify(editing.member ? { role } : { subject, role }),
            });
            showToast(editing.member ? `Role updated in ${editing.namespace}.` : `Member added to ${editing.namespace}.`);
            if (state.memberEditing === editing) {
                elements.memberDialog.close();
                state.memberEditing = null;
            }
            if (editing.namespace === state.namespace)
                await loadAdmin();
        }
        catch (error) {
            if (state.memberEditing !== editing)
                return;
            elements.memberDialogError.textContent = errorMessage(error);
            elements.memberDialogError.hidden = false;
            if (editing.member) {
                await loadAdmin();
                if (state.memberEditing !== editing)
                    return;
                state.memberEditing = null;
                elements.memberDialogError.textContent += ' Close this dialog and check the member’s current role before trying again.';
            }
        }
        finally {
            state.memberSaving = false;
            if (state.memberEditing === editing) {
                elements.memberSave.disabled = false;
                elements.memberSubject.disabled = Boolean(editing.member);
                elements.memberRole.disabled = false;
            }
        }
    }
    async function removeMember(member, namespace, button) {
        const ownMembership = member.username === state.memberInventory?.currentUser;
        if (!window.confirm(`Remove ${memberName(member)} from ${namespace}?${ownMembership ? ' This may remove your access to this namespace.' : ''} Access through groups or external assignments remains.`))
            return;
        button.disabled = true;
        elements.memberError.hidden = true;
        try {
            await api(memberPath(member, namespace), { method: 'DELETE' });
            showToast(`Direct membership removed from ${namespace}.`);
        }
        catch (error) {
            if (namespace !== state.namespace)
                return;
            elements.memberError.textContent = errorMessage(error);
            elements.memberError.hidden = false;
        }
        finally {
            if (namespace === state.namespace)
                await Promise.all([loadMembers({ preserveError: true }), loadAdminResources()]);
            button.disabled = false;
        }
    }
    function adminResourcePath(resource, namespace, name) {
        const path = `/api/admin/${encodeURIComponent(resource)}/${encodeURIComponent(namespace)}`;
        return name ? `${path}/${encodeURIComponent(name)}` : path;
    }
    async function loadAdmin() {
        await Promise.all([loadMembers(), loadAdminResources()]);
    }
    async function loadAdminResources() {
        if (!state.namespace) {
            elements.adminCollections.replaceChildren();
            elements.adminStatus.hidden = false;
            elements.adminStatus.textContent = 'Select a namespace to manage configuration.';
            return;
        }
        const namespace = state.namespace;
        const generation = ++state.adminGeneration;
        elements.adminStatus.hidden = false;
        elements.adminStatus.textContent = 'Loading configuration…';
        elements.adminCollections.replaceChildren();
        try {
            const collections = await api(`/api/admin?namespace=${encodeURIComponent(namespace)}`);
            if (generation !== state.adminGeneration || namespace !== state.namespace)
                return;
            elements.adminStatus.hidden = collections.length > 0;
            elements.adminStatus.textContent = 'You do not have permission to list configuration resources in this namespace.';
            for (const collection of collections) {
                const card = document.createElement('section');
                card.className = 'admin-card';
                const header = document.createElement('div');
                header.className = 'admin-card-header';
                const heading = document.createElement('div');
                const title = document.createElement('h2');
                title.textContent = `${collection.label} · ${collection.items.length}`;
                const description = document.createElement('p');
                description.textContent = resourceDescriptions[collection.resource];
                heading.append(title, description);
                header.append(heading);
                if (collection.canCreate) {
                    const create = document.createElement('button');
                    create.type = 'button';
                    create.className = 'secondary-button';
                    create.textContent = 'Create';
                    create.setAttribute('aria-label', `Create ${collection.kind}`);
                    create.addEventListener('click', () => { void openAdminEditor(collection); });
                    header.append(create);
                }
                card.append(header);
                for (const item of collection.items) {
                    const row = document.createElement('div');
                    row.className = 'admin-resource-row';
                    const info = document.createElement('div');
                    const name = document.createElement('div');
                    name.className = 'admin-resource-name';
                    name.textContent = item.name;
                    const status = document.createElement('div');
                    status.className = 'admin-resource-status';
                    status.textContent = resourceStatus(item);
                    info.append(name, status);
                    const actions = document.createElement('div');
                    actions.className = 'admin-resource-actions';
                    if (item.canGet) {
                        const edit = document.createElement('button');
                        edit.type = 'button';
                        edit.className = 'secondary-button';
                        edit.textContent = item.canUpdate ? 'Edit YAML' : 'View YAML';
                        edit.setAttribute('aria-label', `${edit.textContent} for ${collection.kind} ${item.name}`);
                        edit.addEventListener('click', () => { void openAdminEditor(collection, item); });
                        actions.append(edit);
                    }
                    if (item.canDelete) {
                        const remove = document.createElement('button');
                        remove.type = 'button';
                        remove.className = 'secondary-button danger';
                        remove.textContent = 'Delete';
                        remove.setAttribute('aria-label', `Delete ${collection.kind} ${item.name}`);
                        remove.addEventListener('click', () => { void deleteAdminResource(collection, item, remove); });
                        actions.append(remove);
                    }
                    row.append(info, actions);
                    card.append(row);
                }
                if (!collection.items.length) {
                    const empty = document.createElement('div');
                    empty.className = 'resource-empty';
                    empty.textContent = `No ${collection.label.toLowerCase()} in ${namespace}.`;
                    card.append(empty);
                }
                elements.adminCollections.append(card);
            }
        }
        catch (error) {
            if (generation !== state.adminGeneration || namespace !== state.namespace)
                return;
            elements.adminStatus.textContent = `Unable to load configuration: ${errorMessage(error)}`;
        }
    }
    function defaultAdminYAML(collection) {
        const specs = {
            workspaces: '  repo: https://github.com/your-org/your-repo\n',
            agentconfigs: '  agentsMD: |\n    Describe the shared instructions for your agents.\n',
            workerpools: `  replicas: 1
  worker:
    type: codex
    credentials:
      type: api-key
      secretRef:
        name: codex-credentials
    workspaceRef:
      name: my-workspace
  volumeClaimTemplate:
    accessModes: [ReadWriteOnce]
    resources:
      requests:
        storage: 10Gi
`,
        };
        return `apiVersion: kelos.dev/v1alpha2
kind: ${collection.kind}
metadata:
  name: my-${collection.kind.toLowerCase()}
  namespace: ${JSON.stringify(state.namespace)}
spec:
${specs[collection.resource]}`;
    }
    async function openAdminEditor(collection, item) {
        const generation = ++state.adminEditorGeneration;
        const namespace = state.namespace;
        const editable = item ? item.canUpdate : collection.canCreate;
        state.adminEditing = null;
        elements.adminEditorTitle.textContent = item ? `${editable ? 'Edit' : 'View'} ${collection.kind} ${item.name}` : `Create ${collection.kind}`;
        elements.adminEditorDescription.textContent = `Namespace: ${namespace}. ${editable ? 'Edit the manifest, then save to the cluster.' : 'You have read-only access to this resource.'}`;
        elements.adminEditorError.hidden = true;
        elements.adminYAML.value = '';
        elements.adminYAML.disabled = true;
        elements.adminSave.hidden = !editable;
        elements.adminSave.disabled = true;
        elements.adminSave.textContent = item ? 'Save changes' : 'Create resource';
        elements.adminEditor.showModal();
        try {
            const yaml = item
                ? (await api(adminResourcePath(collection.resource, namespace, item.name))).yaml
                : defaultAdminYAML(collection);
            if (generation !== state.adminEditorGeneration || namespace !== state.namespace)
                return;
            elements.adminYAML.value = yaml;
            elements.adminYAML.disabled = false;
            elements.adminYAML.readOnly = !editable;
            elements.adminSave.disabled = !editable || state.adminSaving;
            if (editable)
                state.adminEditing = { resource: collection.resource, namespace, name: item?.name };
            elements.adminYAML.focus();
            elements.adminYAML.setSelectionRange(0, 0);
            elements.adminYAML.scrollTop = 0;
        }
        catch (error) {
            if (generation !== state.adminEditorGeneration)
                return;
            elements.adminEditorError.textContent = errorMessage(error);
            elements.adminEditorError.hidden = false;
        }
    }
    async function saveAdminResource() {
        const editing = state.adminEditing;
        if (!editing || state.adminSaving)
            return;
        const generation = state.adminEditorGeneration;
        state.adminSaving = true;
        elements.adminSave.disabled = true;
        elements.adminEditorError.hidden = true;
        try {
            const saved = await api(adminResourcePath(editing.resource, editing.namespace, editing.name), {
                method: editing.name ? 'PUT' : 'POST',
                headers: { 'Content-Type': 'application/yaml' },
                body: elements.adminYAML.value,
            });
            if (generation === state.adminEditorGeneration)
                elements.adminEditor.close();
            showToast(`Resource ${saved.name} saved in ${editing.namespace}.`);
            if (editing.namespace === state.namespace) {
                await Promise.all([loadAdmin(), loadResources(), loadOptions().catch(error => showToast(errorMessage(error)))]);
            }
        }
        catch (error) {
            if (generation !== state.adminEditorGeneration)
                return;
            elements.adminEditorError.textContent = errorMessage(error);
            elements.adminEditorError.hidden = false;
        }
        finally {
            state.adminSaving = false;
            elements.adminSave.disabled = !state.adminEditing;
        }
    }
    async function deleteAdminResource(collection, item, button) {
        const namespace = state.namespace;
        if (!window.confirm(`Delete ${collection.kind} "${item.name}" in ${namespace}? Resources that use it may stop working. This cannot be undone.`))
            return;
        button.disabled = true;
        try {
            await api(adminResourcePath(collection.resource, namespace, item.name), { method: 'DELETE' });
            showToast(`${collection.kind} ${item.name} deleted from ${namespace}.`);
            if (namespace === state.namespace) {
                await Promise.all([loadAdmin(), loadResources(), loadOptions().catch(error => showToast(errorMessage(error)))]);
            }
        }
        catch (error) {
            showToast(errorMessage(error));
        }
        finally {
            button.disabled = false;
        }
    }
    async function loadResources({ quiet = false } = {}) {
        if (!state.namespace)
            return;
        const namespace = state.namespace;
        const generation = state.namespaceGeneration;
        const listGeneration = ++state.resourceListGeneration;
        try {
            const inventory = await api(`/api/resources?namespace=${encodeURIComponent(namespace)}`);
            if (generation !== state.namespaceGeneration || listGeneration !== state.resourceListGeneration)
                return;
            state.resourceGroups = inventory.groups || [];
            state.resourceRelationships = inventory.relationships || [];
            renderResourceKindOptions();
            renderOverview();
            renderResources();
            if (state.resourceDetail) {
                const { collection, item } = state.resourceDetail;
                const current = resourceCollections().find(candidate => candidate.resource === collection.resource)?.items.find(candidate => candidate.name === item.name);
                if (current) {
                    state.resourceDetail = { collection, item: current };
                    renderResourceDetailSummary();
                }
                else {
                    const restoreFocus = elements.resourceDetailPanel.contains(document.activeElement);
                    closeResourceDetail(restoreFocus);
                    showToast(`${collection.kind} ${item.name} no longer exists`);
                }
            }
        }
        catch (error) {
            if (!quiet && generation === state.namespaceGeneration && listGeneration === state.resourceListGeneration)
                showToast(errorMessage(error));
        }
    }
    async function refreshConsole() {
        try {
            if (state.consoleView === 'admin')
                await loadAdmin();
            await Promise.all([loadSessions(), loadOptions(), loadResources()]);
        }
        catch (error) {
            showToast(errorMessage(error));
        }
    }
    function resourceDetailTabs() {
        return [
            [elements.resourceDetailSummaryTab, elements.resourceDetailSummaryPanel, 'summary'],
            [elements.resourceDetailRelationshipsTab, elements.resourceDetailRelationshipsPanel, 'relationships'],
            [elements.resourceDetailLogsTab, elements.resourceDetailLogsPanel, 'logs'],
            [elements.resourceDetailManifestTab, elements.resourceDetailManifestPanel, 'manifest'],
        ];
    }
    function setResourceDetailView(view) {
        for (const [tab, panel, name] of resourceDetailTabs()) {
            const selected = view === name && !tab.hidden;
            panel.hidden = !selected;
            tab.setAttribute('aria-selected', String(selected));
            tab.tabIndex = selected ? 0 : -1;
        }
    }
    function handleResourceDetailTabKeydown(event) {
        const tabs = resourceDetailTabs().map(([tab]) => tab).filter(tab => !tab.hidden);
        const current = tabs.indexOf(event.target);
        if (current < 0)
            return;
        let target;
        if (event.key === 'ArrowLeft')
            target = tabs[(current - 1 + tabs.length) % tabs.length];
        if (event.key === 'ArrowRight')
            target = tabs[(current + 1) % tabs.length];
        if (event.key === 'Home')
            target = tabs[0];
        if (event.key === 'End')
            target = tabs[tabs.length - 1];
        if (!target)
            return;
        event.preventDefault();
        target.click();
        target.focus();
    }
    function renderResourceDetailSummary() {
        const entry = state.resourceDetail;
        if (!entry)
            return;
        const { collection, item } = entry;
        const focusedRelationship = elements.resourceDetailRelationships.contains(document.activeElement)
            ? document.activeElement.dataset.relationshipKey : undefined;
        elements.resourceDetailSummary.replaceChildren();
        for (const [label, value] of [
            ['Kind', collection.kind], ['Namespace', item.namespace], ['Name', item.name],
            ['Status', resourceStatus(item)], ['Created', item.createdAt ? new Date(item.createdAt).toLocaleString() : '—'],
        ]) {
            const term = document.createElement('dt');
            term.textContent = label;
            const description = document.createElement('dd');
            description.textContent = value;
            if (label === 'Status') {
                description.className = 'resource-row-phase';
                description.dataset.state = resourceStatus(item).toLowerCase();
            }
            elements.resourceDetailSummary.append(term, description);
        }
        elements.resourceDetailMessage.textContent = item.message || '';
        elements.resourceDetailMessage.hidden = !item.message;
        const relationships = resourceRelationshipsForFocus(state.resourceRelationships, resourceReferenceKey({ resource: collection.resource, name: item.name }));
        elements.resourceDetailRelationships.replaceChildren();
        for (const [title, edges, incoming] of [
            ['Related from', relationships.incoming, true], ['Connects to', relationships.outgoing, false],
        ]) {
            const heading = document.createElement('h3');
            heading.textContent = title;
            elements.resourceDetailRelationships.append(heading);
            if (!edges.length) {
                const empty = document.createElement('p');
                empty.textContent = 'No relationships';
                elements.resourceDetailRelationships.append(empty);
            }
            for (const edge of edges) {
                const reference = incoming ? edge.source : edge.target;
                const related = resourceEntryForReference(reference);
                const button = document.createElement('button');
                button.type = 'button';
                button.className = 'resource-related-button';
                button.dataset.relationshipKey = `${incoming ? 'incoming' : 'outgoing'}/${resourceReferenceKey(reference)}/${edge.relationship}`;
                button.textContent = `${related.collection.kind}/${related.item.name} · ${edge.relationship}${edge.inferred ? ' (selector or label match)' : ''}`;
                button.disabled = Boolean(related.item.missing);
                if (related.item.missing)
                    button.textContent += ' · Missing';
                button.addEventListener('click', () => openResourceDetail(related.collection, related.item));
                elements.resourceDetailRelationships.append(button);
            }
        }
        if (focusedRelationship) {
            const button = Array.from(elements.resourceDetailRelationships.querySelectorAll('button'))
                .find(candidate => candidate.dataset.relationshipKey === focusedRelationship && !candidate.disabled);
            (button || elements.resourceDetailRelationshipsTab).focus();
        }
    }
    function closeResourceDetail(restoreFocus = true, { updateLocation = true } = {}) {
        const entry = state.resourceDetail;
        state.resourceDetailGeneration++;
        state.resourceDetailLogGeneration++;
        state.resourceDetail = null;
        state.resourceDetailTask = null;
        state.resourceDetailSpawner = null;
        elements.resourceDetailPanel.hidden = true;
        if (state.consoleView === 'resource')
            state.consoleView = 'resources';
        renderResources();
        if (updateLocation)
            updateConsoleLocation();
        if (restoreFocus) {
            const key = entry ? resourceReferenceKey({ resource: entry.collection.resource, name: entry.item.name }) : '';
            const button = Array.from(elements.resourceList.querySelectorAll('a[data-resource-key]')).find(candidate => candidate.dataset.resourceKey === key);
            if (!elements.resourceInventoryPanel.hidden && button)
                button.focus();
            else if (!elements.resourceDiagramPanel.hidden) {
                const link = elements.resourceDiagram.querySelector(`a[data-resource-key="${CSS.escape(key)}"]`);
                (link || elements.resourceRelationshipFocus).focus();
            }
            else
                elements.resourceInventoryTab.focus();
        }
    }
    function showResourceDetailDiagram() {
        const entry = state.resourceDetail;
        if (!entry)
            return;
        closeResourceDetail(false);
        if (hiddenGraphTypes.delete(entry.collection.resource)) {
            renderGraphTypeOptions();
            renderResourceRelationshipFocusOptions();
        }
        setResourceView('diagram');
        focusResource({ resource: entry.collection.resource, name: entry.item.name });
        elements.resourceRelationshipFocus.focus();
    }
    async function loadResourceTaskLogs(item, detailGeneration) {
        const logGeneration = ++state.resourceDetailLogGeneration;
        elements.refreshResourceLogs.disabled = true;
        elements.resourceDetailLogs.textContent = 'Loading logs…';
        try {
            const logs = await apiText(`/api/resources/tasks/${encodeURIComponent(item.namespace)}/${encodeURIComponent(item.name)}/logs`);
            if (detailGeneration !== state.resourceDetailGeneration || logGeneration !== state.resourceDetailLogGeneration)
                return;
            elements.resourceDetailLogs.textContent = logs || 'No logs yet.';
        }
        catch (error) {
            if (detailGeneration !== state.resourceDetailGeneration || logGeneration !== state.resourceDetailLogGeneration)
                return;
            elements.resourceDetailLogs.textContent = errorMessage(error);
        }
        finally {
            if (detailGeneration === state.resourceDetailGeneration && logGeneration === state.resourceDetailLogGeneration) {
                elements.refreshResourceLogs.disabled = false;
            }
        }
    }
    async function openResourceDetail(collection, item, { updateLocation = true } = {}) {
        item = resourceCollections().find(candidate => candidate.resource === collection.resource)?.items.find(candidate => candidate.namespace === item.namespace && candidate.name === item.name) || item;
        state.resourceDetail = { collection, item };
        elements.backToResources.setAttribute('href', `/namespaces/${encodeURIComponent(item.namespace)}/resources`);
        setConsoleView('resource', { updateLocation });
        const generation = ++state.resourceDetailGeneration;
        const showTaskLogs = collection.resource === 'tasks';
        elements.resourceDetailTitle.textContent = `${collection.kind} ${item.name}`;
        elements.resourceDetailSubtitle.textContent = `${item.namespace}/${item.name}`;
        elements.resourceDetailLogsTab.hidden = !showTaskLogs;
        renderResourceDetailSummary();
        state.resourceDetailSpawner = collection.resource === 'taskspawners' ? { namespace: item.namespace, name: item.name } : null;
        elements.taskSpawnerLifecycle.hidden = !state.resourceDetailSpawner;
        elements.taskSpawnerLifecycleButton.disabled = true;
        elements.taskSpawnerLifecycleButton.textContent = 'Suspend';
        elements.taskSpawnerLifecycleStatus.textContent = 'Loading suspension state…';
        elements.taskSpawnerLifecycleError.textContent = '';
        elements.taskSpawnerRunForm.hidden = !state.resourceDetailSpawner;
        elements.taskSpawnerRunValues.value = '';
        elements.taskSpawnerRunError.textContent = '';
        elements.taskSpawnerRunButton.disabled = true;
        elements.taskSpawnerRunButton.textContent = 'Run task';
        state.resourceDetailTask = showTaskLogs ? { namespace: item.namespace, name: item.name } : null;
        if (!showTaskLogs) {
            state.resourceDetailLogGeneration++;
            elements.refreshResourceLogs.disabled = true;
            elements.resourceDetailLogs.textContent = '';
        }
        elements.resourceDetailYAML.textContent = 'Loading manifest…';
        setResourceDetailView('summary');
        elements.resourceDetailPanel.hidden = false;
        renderResources();
        elements.resourceDetailTitle.focus();
        const manifestRequest = (async () => {
            try {
                const detail = await api(`/api/resources/${encodeURIComponent(collection.resource)}/${encodeURIComponent(item.namespace)}/${encodeURIComponent(item.name)}`);
                if (generation !== state.resourceDetailGeneration)
                    return;
                collection = { ...collection, kind: detail.kind || collection.kind };
                state.resourceDetail.collection = collection;
                elements.resourceDetailTitle.textContent = `${collection.kind} ${item.name}`;
                renderResourceDetailSummary();
                elements.resourceDetailYAML.textContent = detail.yaml;
                elements.taskSpawnerRunButton.disabled = !state.resourceDetailSpawner;
                if (state.resourceDetailSpawner)
                    updateTaskSpawnerSuspension(detail);
            }
            catch (error) {
                if (generation !== state.resourceDetailGeneration)
                    return;
                elements.resourceDetailYAML.textContent = errorMessage(error);
                if (state.resourceDetailSpawner)
                    elements.taskSpawnerLifecycleStatus.textContent = 'Suspension state unavailable.';
            }
        })();
        const logsRequest = showTaskLogs ? loadResourceTaskLogs(state.resourceDetailTask, generation) : Promise.resolve();
        await Promise.all([manifestRequest, logsRequest]);
    }
    function updateTaskSpawnerSuspension(detail) {
        const spawner = state.resourceDetailSpawner;
        if (!spawner)
            return;
        spawner.suspended = !!detail.suspended;
        elements.resourceDetailYAML.textContent = detail.yaml;
        elements.taskSpawnerLifecycleButton.textContent = spawner.suspended ? 'Resume' : 'Suspend';
        elements.taskSpawnerLifecycleButton.disabled = false;
        elements.taskSpawnerLifecycleStatus.textContent = spawner.suspended
            ? 'Automatic task creation is suspended.' : 'Automatic task creation is enabled.';
    }
    async function toggleTaskSpawnerSuspension() {
        const spawner = state.resourceDetailSpawner;
        if (!spawner || elements.taskSpawnerLifecycleButton.disabled)
            return;
        const generation = state.resourceDetailGeneration;
        const action = spawner.suspended ? 'resume' : 'suspend';
        elements.taskSpawnerLifecycleButton.disabled = true;
        elements.taskSpawnerLifecycleButton.textContent = spawner.suspended ? 'Resuming…' : 'Suspending…';
        elements.taskSpawnerLifecycleError.textContent = '';
        try {
            const detail = await api(`/api/resources/taskspawners/${encodeURIComponent(spawner.namespace)}/${encodeURIComponent(spawner.name)}/${action}`, { method: 'POST' });
            showToast(`TaskSpawner ${spawner.name} ${action} requested`);
            void loadResources();
            if (generation !== state.resourceDetailGeneration)
                return;
            updateTaskSpawnerSuspension(detail);
        }
        catch (error) {
            if (generation !== state.resourceDetailGeneration)
                return;
            elements.taskSpawnerLifecycleError.textContent = errorMessage(error);
        }
        finally {
            if (generation === state.resourceDetailGeneration) {
                elements.taskSpawnerLifecycleButton.disabled = false;
                elements.taskSpawnerLifecycleButton.textContent = spawner.suspended ? 'Resume' : 'Suspend';
            }
        }
    }
    async function runTaskSpawner(event) {
        event.preventDefault();
        const spawner = state.resourceDetailSpawner;
        if (!spawner || elements.taskSpawnerRunButton.disabled)
            return;
        const generation = state.resourceDetailGeneration;
        elements.taskSpawnerRunButton.disabled = true;
        elements.taskSpawnerRunButton.textContent = 'Creating task…';
        elements.taskSpawnerRunError.textContent = '';
        try {
            const task = await api(`/api/resources/taskspawners/${encodeURIComponent(spawner.namespace)}/${encodeURIComponent(spawner.name)}/run`, {
                method: 'POST',
                body: JSON.stringify({ values: elements.taskSpawnerRunValues.value }),
            });
            showToast(`Created Task ${task.name}`);
            void loadResources();
            if (generation !== state.resourceDetailGeneration)
                return;
            await openResourceDetail({ resource: 'tasks', kind: 'Task', label: 'Tasks' }, task);
        }
        catch (error) {
            if (generation !== state.resourceDetailGeneration)
                return;
            elements.taskSpawnerRunError.textContent = errorMessage(error);
        }
        finally {
            if (generation === state.resourceDetailGeneration) {
                elements.taskSpawnerRunButton.disabled = false;
                elements.taskSpawnerRunButton.textContent = 'Run task';
            }
        }
    }
    const pendingCompletionReads = new Map();
    const rejectedCompletionReads = new Map();
    const completionReadsInFlight = new Map();
    let bulkReadGeneration = null;
    let completionReadFrame = null;
    function hasUnreadCompletion(session) {
        const notification = session.lastNotification;
        return !session.resetting && notification && ['TurnCompleted', 'TurnFailed'].includes(notification.type)
            ? session.readNotificationId !== notification.id : false;
    }
    function sessionAttentionLabel(session) {
        if (session.resetting)
            return '';
        if (session.lastNotification?.type === 'InputRequested') {
            return session.phase === 'Ready' && !session.userSuspended ? 'Input requested' : '';
        }
        if (!hasUnreadCompletion(session))
            return '';
        return session.lastNotification?.type === 'TurnFailed' ? 'Failed · Unread' : 'Completed · Unread';
    }
    function syncCompletionReads(sessions) {
        if (state.consoleView === 'sessionGraph')
            return;
        const current = new Set(sessions.map(sessionViewKey));
        for (const reads of [pendingCompletionReads, rejectedCompletionReads]) {
            for (const key of reads.keys()) {
                if (key.startsWith(`${state.namespace}/`) && !current.has(key))
                    reads.delete(key);
            }
        }
        for (const session of sessions) {
            const key = sessionViewKey(session);
            const id = pendingCompletionReads.get(key);
            if (!id || session.resetting || session.lastNotification?.id !== id
                || rejectedCompletionReads.get(key) === id)
                continue;
            if (session.readNotificationId === id) {
                pendingCompletionReads.delete(key);
                continue;
            }
            void saveCompletionRead(session, id);
        }
    }
    function saveCompletionRead(session, notificationID, { render = true } = {}) {
        const key = `${sessionViewKey(session)}/${notificationID}`;
        const existing = completionReadsInFlight.get(key);
        if (existing)
            return existing;
        const request = postCompletionRead(session, notificationID).then(saved => {
            completionReadsInFlight.delete(key);
            if (saved && render)
                renderSessions();
            return saved;
        });
        completionReadsInFlight.set(key, request);
        return request;
    }
    async function postCompletionRead(session, notificationID) {
        const key = sessionViewKey(session);
        const generation = state.namespaceGeneration;
        try {
            await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/read`, {
                method: 'POST', body: JSON.stringify({ uid: session.uid, notificationId: notificationID }),
            });
            if (pendingCompletionReads.get(key) === notificationID)
                pendingCompletionReads.delete(key);
            if (generation !== state.namespaceGeneration)
                return false;
            // A list requested before the acknowledgment may still contain the unread state.
            state.sessionListGeneration++;
            for (const current of [...state.sessions, ...(state.selected ? [state.selected] : [])]) {
                if (sessionViewKey(current) === key && current.lastNotification?.id === notificationID) {
                    current.readNotificationId = notificationID;
                }
            }
            return true;
        }
        catch (error) {
            const status = error?.status;
            if (status && [400, 403, 404].includes(status)) {
                rejectedCompletionReads.set(key, notificationID);
                if (pendingCompletionReads.get(key) === notificationID)
                    pendingCompletionReads.delete(key);
            }
            return false;
        }
    }
    function hasUnreadSuccess(session) {
        return session.namespace === state.namespace && !!session.uid && session.lastNotification?.type === 'TurnCompleted'
            && hasUnreadCompletion(session);
    }
    async function markAllCompletedRead() {
        const generation = state.namespaceGeneration;
        if (bulkReadGeneration === generation)
            return;
        const targets = state.sessions.filter(hasUnreadSuccess).map(({ namespace, name, uid, lastNotification }) => ({ namespace, name, uid, notificationID: lastNotification.id }));
        if (!targets.length)
            return;
        bulkReadGeneration = generation;
        renderSessionAttentionCount();
        let saved = 0;
        const queue = targets.values();
        async function worker() {
            for (const target of queue) {
                if (generation !== state.namespaceGeneration)
                    return;
                if (await saveCompletionRead(target, target.notificationID, { render: false }))
                    saved++;
            }
        }
        try {
            await Promise.all(Array.from({ length: Math.min(3, targets.length) }, worker));
        }
        finally {
            if (generation === state.namespaceGeneration) {
                bulkReadGeneration = null;
                renderSessions();
            }
        }
        if (generation !== state.namespaceGeneration)
            return;
        if (saved === targets.length) {
            showToast(`Marked ${saved} completion${saved === 1 ? '' : 's'} as read`);
        }
        else {
            showToast(`Marked ${saved} of ${targets.length} as read. Retry any remaining completions.`);
            void loadSessions({ quiet: true });
        }
    }
    function renderSessionAttentionCount() {
        const marking = bulkReadGeneration === state.namespaceGeneration;
        elements.markCompletedRead.hidden = !marking && !state.sessions.some(hasUnreadSuccess);
        elements.markCompletedRead.disabled = marking;
        elements.markCompletedRead.textContent = marking ? 'Marking as read…' : 'Mark all completed as read';
        const count = state.sessions.filter(sessionAttentionLabel).length;
        elements.sessionsAttentionCount.hidden = count === 0;
        elements.sessionsAttentionCount.textContent = String(count);
        elements.sessionsButton.setAttribute('aria-label', count ? `Sessions, ${count} needing attention in ${state.namespace}` : 'Sessions');
    }
    function markVisibleCompletionRead() {
        const session = state.selected;
        if (!session || session.resetting || !viewingSession(session)
            || state.replayingHistory || !state.currentView?.historyLoaded
            || document.querySelector('dialog[open]')
            || elements.sidebar.classList.contains('open'))
            return;
        const dividers = Array.from(elements.messages.querySelectorAll('.turn-divider'))
            .filter(divider => divider.dataset.notificationId);
        const divider = dividers.at(-1);
        if (!divider)
            return;
        const id = divider.dataset.notificationId;
        if (session.readNotificationId === id || rejectedCompletionReads.get(sessionViewKey(session)) === id)
            return;
        const viewport = elements.messages.getBoundingClientRect();
        const bounds = divider.getBoundingClientRect();
        if (bounds.height <= 0 || bounds.bottom <= viewport.top || bounds.top >= viewport.bottom)
            return;
        pendingCompletionReads.set(sessionViewKey(session), id);
        syncCompletionReads(state.sessions);
    }
    function scheduleCompletionRead() {
        if (completionReadFrame !== null)
            return;
        completionReadFrame = window.requestAnimationFrame(() => {
            completionReadFrame = null;
            markVisibleCompletionRead();
        });
    }
    function sessionKey(session) {
        return `${session.namespace}/${session.name}`;
    }
    function sessionDisplayName(session) {
        return session?.displayName || session?.name || '';
    }
    function sessionViewKey(session) {
        return `${sessionKey(session)}/${session.uid || 'unknown'}`;
    }
    function selectedSubsession(session = state.selected) {
        return session ? state.subsessionSelections.get(sessionViewKey(session)) || '' : '';
    }
    function conversationViewKey(session) {
        const child = selectedSubsession(session);
        return sessionViewKey(session) + (child ? `/subsessions/${child}` : '');
    }
    function conversationDraftKey(session) {
        const child = selectedSubsession(session);
        return sessionKey(session) + (child ? `/subsessions/${child}` : '');
    }
    function conversationLabel(conversation) {
        if (conversation.waitingForInput)
            return 'Waiting for input';
        if (conversation.active)
            return 'Working';
        if (conversation.notificationType === 'TurnFailed')
            return 'Failed';
        return conversation.notificationType === 'TurnCompleted' ? 'Completed' : 'Idle';
    }
    function renderSubsessionForm() {
        const disconnected = !state.socket || state.socket.readyState !== WebSocket.OPEN;
        const pending = Boolean(state.subsessionRequestID);
        elements.createSubsession.disabled = disconnected || pending;
        elements.createSubsession.textContent = pending ? 'Creating…' : 'Create subsession';
        elements.subsessionName.readOnly = pending;
        elements.cancelSubsession.disabled = pending;
    }
    function renderConversationHeading() {
        const session = state.selected;
        const id = selectedSubsession();
        const conversations = session ? state.subsessions.get(sessionViewKey(session)) || [] : [];
        const current = conversations.find(conversation => conversation.id === id);
        elements.conversationParent.hidden = !session || !id;
        elements.conversationParent.textContent = sessionDisplayName(session);
        elements.sharedWorkspace.hidden = !session || conversations.length < 2;
        elements.conversationStatus.hidden = !session || !current;
        const status = current && session ? (session.phase === 'Ready' && !session.resetting ? conversationLabel(current) : sessionDisplayStatus(session)) : '';
        elements.conversationStatus.textContent = status;
        elements.conversationStatus.dataset.state = status;
        if (session)
            elements.title.textContent = id ? current?.name || 'Subsession' : sessionDisplayName(session);
        elements.displayNameButton.hidden = !session || Boolean(id);
    }
    function openSubsessionDialog(session) {
        if (!state.selected || sessionViewKey(state.selected) !== sessionViewKey(session))
            selectSession(session, true, { subsessionID: selectedSubsession(session) });
        state.subsessionNotificationID = '';
        elements.subsessionForm.reset();
        elements.subsessionError.textContent = '';
        elements.subsessionError.hidden = true;
        elements.subsessionDialogDescription.textContent = `Start an independent conversation in ${sessionDisplayName(session)}. Files and the Git branch are shared; conversation context starts fresh.`;
        renderSubsessionForm();
        elements.subsessionDialog.showModal();
        elements.subsessionName.focus();
    }
    function submitSubsession() {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN || !state.subsessionRequestID)
            return;
        state.socket.send(JSON.stringify({ type: 'subsession.create', requestId: state.subsessionRequestID, text: state.subsessionRequestText }));
    }
    async function requestSubsessionDeletion(session, conversation) {
        const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const socket = new WebSocket(`${protocol}//${location.host}/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/connect`);
        const requestId = sessionRequestID('subsession-delete');
        let timeout;
        try {
            return await new Promise((resolve, reject) => {
                timeout = window.setTimeout(() => reject(new Error('Subsession deletion timed out')), 30000);
                socket.addEventListener('open', () => socket.send(JSON.stringify({ type: 'subsession.delete', subsessionId: conversation.id, requestId })));
                socket.addEventListener('message', event => {
                    try {
                        const response = JSON.parse(event.data);
                        if (response.type === 'error')
                            reject(new Error(response.text || 'Subsession deletion failed'));
                        else if (response.requestId === requestId && response.type === 'subsessions' && Array.isArray(response.subsessions))
                            resolve(response.subsessions);
                    }
                    catch (error) {
                        reject(error);
                    }
                });
                socket.addEventListener('error', () => reject(new Error('Could not connect to the Session runtime')));
                socket.addEventListener('close', () => reject(new Error('Session runtime disconnected during deletion')));
            });
        }
        finally {
            window.clearTimeout(timeout);
            socket.close();
        }
    }
    async function deleteSubsession(session, conversation) {
        const key = `${sessionViewKey(session)}/subsessions/${conversation.id}`;
        if (!conversation.id || session.phase !== 'Ready' || session.resetting || state.deletingSubsessions.has(key))
            return;
        if (!window.confirm(`Delete subsession ${conversation.name} in ${sessionDisplayName(session)}? This stops its work and permanently deletes its retained Kelos history. Shared workspace files are preserved.`))
            return;
        state.deletingSubsessions.add(key);
        renderSessions();
        try {
            await requestSubsessionDeletion(session, conversation);
            const currentSession = state.sessions.find(current => sessionViewKey(current) === sessionViewKey(session));
            if (!currentSession)
                return;
            const current = state.subsessions.get(sessionViewKey(currentSession));
            if (current)
                updateSubsessions(currentSession, current.filter(child => child.id !== conversation.id));
        }
        catch (error) {
            showToast(`Could not delete subsession ${conversation.name}: ${errorMessage(error)}`);
        }
        finally {
            state.deletingSubsessions.delete(key);
            renderSessions();
        }
    }
    function updateSubsessions(session, conversations) {
        const key = sessionViewKey(session);
        const previous = state.subsessions.get(key) || [];
        const selected = selectedSubsession(session);
        state.subsessions.set(key, conversations);
        if (selected && !conversations.some(conversation => conversation.id === selected)) {
            if (state.selected && sessionViewKey(state.selected) === key)
                selectSession(session, false, { subsessionID: '' });
            else
                state.subsessionSelections.set(key, '');
        }
        const removed = new Set([...previous.map(conversation => conversation.id), selected]
            .filter(id => id && !conversations.some(conversation => conversation.id === id)));
        for (const id of removed) {
            state.sessionViews.delete(`${key}/subsessions/${id}`);
            const draftKey = `${sessionKey(session)}/subsessions/${id}`;
            state.promptDrafts.delete(draftKey);
            state.attachmentDrafts.delete(draftKey);
        }
        renderSessions();
        if (state.selected && sessionViewKey(state.selected) === key)
            renderConversationHeading();
    }
    function receiveSubsessions(event) {
        if (!state.selected)
            return;
        if (event.type === 'error') {
            state.subsessionRequestID = '';
            state.subsessionRequestText = '';
            elements.subsessionError.textContent = event.text || 'Could not create subsession';
            elements.subsessionError.hidden = false;
            renderSubsessionForm();
            return;
        }
        updateSubsessions(state.selected, event.subsessions || []);
        const notification = state.subsessionNotificationID;
        state.subsessionNotificationID = '';
        const target = notification && event.subsessions?.find(child => child.notificationId === notification);
        if (target && target.id !== selectedSubsession()) {
            selectSession(state.selected, false, { subsessionID: target.id });
            return;
        }
        const created = event.requestId && event.requestId === state.subsessionRequestID;
        if (created && event.subsessionId)
            selectSession(state.selected, false, { subsessionID: event.subsessionId });
    }
    function appendSessionConversations(item, session, parentButton) {
        const key = sessionViewKey(session);
        const conversations = (state.subsessions.get(key) || []).filter(conversation => conversation.id);
        const selected = Boolean(state.selected && sessionViewKey(state.selected) === key);
        if (selected && !selectedSubsession(session))
            parentButton.setAttribute('aria-current', 'page');
        const create = document.createElement('button');
        create.className = 'session-subsession-create';
        create.type = 'button';
        create.textContent = '＋';
        create.title = `New subsession in ${sessionDisplayName(session)}`;
        create.setAttribute('aria-label', create.title);
        create.disabled = session.phase !== 'Ready' || Boolean(session.resetting) || Boolean(state.subsessionRequestID);
        create.addEventListener('click', () => openSubsessionDialog(session));
        item.append(create);
        if (!conversations.length)
            return;
        const list = document.createElement('div');
        list.className = 'session-conversations';
        list.setAttribute('role', 'group');
        list.setAttribute('aria-label', `Conversations in ${sessionDisplayName(session)}`);
        for (const conversation of conversations) {
            const row = document.createElement('div');
            row.className = 'session-conversation-row';
            const button = document.createElement('button');
            button.className = 'session-conversation';
            button.type = 'button';
            if (selected && conversation.id === selectedSubsession(session))
                button.setAttribute('aria-current', 'page');
            const status = session.phase === 'Ready' && !session.resetting ? conversationLabel(conversation) : sessionDisplayStatus(session);
            const dot = document.createElement('span');
            dot.className = 'conversation-dot';
            dot.dataset.state = status;
            dot.setAttribute('aria-hidden', 'true');
            const text = document.createElement('span');
            text.className = 'session-conversation-text';
            const name = document.createElement('span');
            name.className = 'session-conversation-name';
            name.textContent = conversation.name;
            const activity = document.createElement('span');
            activity.className = 'session-conversation-activity';
            activity.textContent = status;
            text.append(name, activity);
            button.append(dot, text);
            button.addEventListener('click', () => selectSession(session, true, { subsessionID: conversation.id }));
            const remove = document.createElement('button');
            remove.className = 'session-conversation-delete';
            remove.type = 'button';
            remove.textContent = '×';
            remove.title = `Delete subsession ${conversation.name}`;
            remove.setAttribute('aria-label', remove.title);
            remove.disabled = session.phase !== 'Ready' || Boolean(session.resetting) || state.deletingSubsessions.has(`${key}/subsessions/${conversation.id}`);
            remove.addEventListener('click', () => { void deleteSubsession(session, conversation); });
            row.append(button, remove);
            list.append(row);
        }
        item.append(list);
    }
    function moveChildren(element) {
        const fragment = document.createDocumentFragment();
        while (element.firstChild)
            fragment.append(element.firstChild);
        return fragment;
    }
    function createSessionView() {
        return {
            messages: document.createDocumentFragment(),
            pending: document.createDocumentFragment(),
            changes: document.createDocumentFragment(),
            lastEventID: 0,
            journalID: '',
            assistantSegmentByTurn: new Map(),
            assistantTextByTurn: new Map(),
            tools: new Map(),
            inputs: new Map(),
            diffs: new Map(),
            fileChanges: new Map(),
            workspaceChanges: null,
            changesScope: 'uncommitted',
            changesBaseRef: '',
            pendingMessage: null,
            activeTurn: false,
            activeTurnID: '',
            activeTurnStartedAt: 0,
            waitingForInput: false,
            interrupting: false,
            runtimeStatus: null,
            replayingHistory: false,
            historyCursor: '',
            runtimeRecoveryActive: false,
            pinHistoryToBottom: false,
            historyLoaded: false,
            statusPlaceholder: false,
        };
    }
    function saveCurrentSessionView() {
        const view = state.currentView;
        if (!view)
            return;
        view.messages = moveChildren(elements.messages);
        view.pending = moveChildren(elements.pending);
        view.changes = moveChildren(elements.changesList);
        view.lastEventID = state.lastEventID;
        view.assistantSegmentByTurn = state.assistantSegmentByTurn;
        view.assistantTextByTurn = state.assistantTextByTurn;
        view.tools = state.tools;
        view.inputs = state.inputs;
        view.diffs = state.diffs;
        view.fileChanges = state.fileChanges;
        view.workspaceChanges = state.workspaceChanges;
        view.changesScope = state.changesScope;
        view.changesBaseRef = state.changesBaseRef;
        view.pendingMessage = state.pendingMessage;
        view.activeTurn = state.activeTurn;
        view.activeTurnID = state.activeTurnID;
        view.activeTurnStartedAt = state.activeTurnStartedAt;
        view.waitingForInput = state.waitingForInput;
        view.interrupting = state.interrupting;
        view.runtimeStatus = state.runtimeStatus;
        view.replayingHistory = state.replayingHistory;
        view.historyCursor = state.historyCursor;
        view.runtimeRecoveryActive = state.runtimeRecoveryActive;
        view.pinHistoryToBottom = state.pinHistoryToBottom;
    }
    function updateFileChangesHeader() {
        renderChangesControls();
        const count = state.fileChanges.size;
        elements.changesCount.textContent = String(count);
        const snapshot = state.workspaceChanges;
        const summary = count === 1 ? '1 changed file' : `${count} changed files`;
        const comparison = state.changesScope === 'branch'
            ? `Committed against ${changesBranchLabel(state.changesBaseRef)} · Merge base ${snapshot?.base?.slice(0, 12)}`
            : `Uncommitted · HEAD ${snapshot?.base?.slice(0, 12)}`;
        elements.changesSummary.textContent = snapshot?.message || (snapshot
            ? `${summary} · ${comparison}${snapshot.truncated ? ' · Diff content truncated' : ''}`
            : 'Loading workspace changes…');
        if (state.changesScope === 'branch' && snapshot?.branchesTruncated) {
            elements.changesSummary.textContent += ' · Branch list truncated';
        }
    }
    function activateSessionView(view) {
        elements.backgroundTaskStatus.textContent = '';
        state.currentView = view;
        state.lastEventID = view.lastEventID;
        state.assistantSegmentByTurn = view.assistantSegmentByTurn;
        state.assistantTextByTurn = view.assistantTextByTurn;
        state.tools = view.tools;
        state.inputs = view.inputs;
        state.diffs = view.diffs;
        state.fileChanges = view.fileChanges;
        state.workspaceChanges = view.workspaceChanges;
        state.changesScope = view.changesScope;
        state.changesBaseRef = view.changesBaseRef;
        state.pendingMessage = view.pendingMessage;
        state.activeTurn = view.activeTurn;
        state.activeTurnID = view.activeTurnID;
        state.activeTurnStartedAt = view.activeTurnStartedAt;
        state.waitingForInput = view.waitingForInput;
        state.interrupting = view.interrupting;
        state.runtimeStatus = view.runtimeStatus;
        state.replayingHistory = view.replayingHistory;
        state.historyCursor = view.historyCursor;
        state.historyLastEventID = 0;
        state.historyPageLoading = false;
        state.historyPageReading = false;
        state.historyPageCursor = '';
        state.historyPageEvents = [];
        state.historyRequestID = '';
        state.runtimeRecoveryActive = view.runtimeRecoveryActive;
        state.pinHistoryToBottom = view.pinHistoryToBottom;
        const hasChanges = view.changes.hasChildNodes();
        elements.messages.replaceChildren(view.messages);
        elements.pending.replaceChildren(view.pending);
        elements.changesList.replaceChildren(view.changes);
        elements.pending.hidden = !state.pendingMessage;
        updateFileChangesHeader();
        if (!hasChanges)
            renderFileChanges();
        refreshSessionProgress();
        renderRuntimeStatus();
        renderHistoryControl();
        updateCurrentRequest();
        updateJumpToLatest();
    }
    function cachedSessionView(session) {
        const key = conversationViewKey(session);
        let view = state.sessionViews.get(key);
        if (view)
            state.sessionViews.delete(key);
        else
            view = createSessionView();
        state.sessionViews.set(key, view);
        while (state.sessionViews.size > maxCachedSessionViews) {
            const oldest = state.sessionViews.keys().next().value;
            if (oldest === undefined)
                break;
            state.sessionViews.delete(oldest);
        }
        return view;
    }
    function discardSessionView(session) {
        if (!session)
            return;
        const key = sessionViewKey(session);
        for (const cached of state.sessionViews.keys()) {
            if (cached === key || cached.startsWith(`${key}/subsessions/`))
                state.sessionViews.delete(cached);
        }
        const prefix = `${sessionKey(session)}/subsessions/`;
        for (const drafts of [state.promptDrafts, state.attachmentDrafts]) {
            for (const draft of drafts.keys())
                if (draft.startsWith(prefix))
                    drafts.delete(draft);
        }
        state.subsessions.delete(key);
        state.subsessionSelections.delete(key);
    }
    function resetCurrentSessionView() {
        elements.backgroundTaskStatus.textContent = '';
        closePromptHistory();
        state.messagesScrollTop = 0;
        state.messagesScrollPaused = false;
        state.jumpToLatestPending = false;
        const view = state.currentView;
        state.lastEventID = 0;
        state.assistantSegmentByTurn = new Map();
        state.assistantTextByTurn = new Map();
        state.tools = new Map();
        state.inputs = new Map();
        state.diffs = new Map();
        state.fileChanges = new Map();
        state.workspaceChanges = null;
        state.pendingMessage = null;
        state.activeTurn = false;
        state.activeTurnID = '';
        state.activeTurnStartedAt = 0;
        state.waitingForInput = false;
        state.interrupting = false;
        state.runtimeStatus = null;
        state.replayingHistory = true;
        state.historyCursor = '';
        state.historyLastEventID = 0;
        state.historyPageLoading = false;
        state.historyPageReading = false;
        state.historyPageCursor = '';
        state.historyPageEvents = [];
        state.historyRequestID = '';
        state.runtimeRecoveryActive = false;
        state.pinHistoryToBottom = true;
        elements.messages.replaceChildren();
        elements.pending.replaceChildren();
        elements.pending.hidden = true;
        hideCurrentRequest();
        elements.jumpToLatest.hidden = true;
        renderFileChanges();
        if (view) {
            view.historyLoaded = false;
            view.statusPlaceholder = false;
            view.lastEventID = 0;
            view.journalID = '';
            view.historyCursor = '';
            view.assistantSegmentByTurn = state.assistantSegmentByTurn;
            view.assistantTextByTurn = state.assistantTextByTurn;
            view.tools = state.tools;
            view.inputs = state.inputs;
            view.diffs = state.diffs;
            view.fileChanges = state.fileChanges;
            view.workspaceChanges = state.workspaceChanges;
            view.pendingMessage = state.pendingMessage;
            view.progress = undefined;
            view.activeTurn = false;
            view.activeTurnID = '';
            view.activeTurnStartedAt = 0;
            view.waitingForInput = false;
            view.interrupting = false;
            view.runtimeStatus = null;
            view.runtimeRecoveryActive = false;
            view.pinHistoryToBottom = true;
        }
        refreshSessionProgress();
        renderRuntimeStatus();
    }
    function formatSessionProgressElapsed(elapsedMilliseconds) {
        const totalSeconds = Math.max(0, Math.floor(elapsedMilliseconds / 1000));
        if (totalSeconds < 60)
            return `${totalSeconds}s`;
        const seconds = totalSeconds % 60;
        const totalMinutes = Math.floor(totalSeconds / 60);
        if (totalMinutes < 60)
            return `${totalMinutes}m ${String(seconds).padStart(2, '0')}s`;
        const minutes = totalMinutes % 60;
        const hours = Math.floor(totalMinutes / 60);
        return `${hours}h ${String(minutes).padStart(2, '0')}m ${String(seconds).padStart(2, '0')}s`;
    }
    function renderSessionProgress(now = Date.now()) {
        const session = state.selected;
        const backgroundTasks = state.runtimeStatus?.backgroundTasks || 0;
        if (!session || session.phase !== 'Ready' || session.resetting || session.userSuspended || (!state.activeTurn && !backgroundTasks)) {
            elements.progress.hidden = true;
            elements.progress.dataset.state = 'idle';
            elements.progressTask.textContent = '';
            elements.progressLabel.textContent = '';
            elements.progressElapsed.textContent = '';
            renderBackgroundTaskProgress(now);
            return;
        }
        const progress = state.activeTurn && session.provider === 'codex' ? state.currentView?.progress : undefined;
        const task = progress?.task ? `Task · ${progress.task}` : '';
        if (elements.progressTask.textContent !== task)
            elements.progressTask.textContent = task;
        let label = progress?.activity || 'Working';
        let status = 'working';
        if (!state.activeTurn) {
            label = `${backgroundTasks} background task${backgroundTasks === 1 ? '' : 's'} running`;
            status = 'background';
        }
        else if (state.interrupting) {
            label = 'Interrupting';
            status = 'interrupting';
        }
        else if (state.waitingForInput) {
            label = 'Waiting for input';
            status = 'waiting';
        }
        if (state.activeTurn && backgroundTasks) {
            label += ` · ${backgroundTasks} background task${backgroundTasks === 1 ? '' : 's'}`;
        }
        const startedAt = state.activeTurnStartedAt || now;
        elements.progress.hidden = false;
        elements.progress.dataset.state = status;
        if (elements.progressLabel.textContent !== label)
            elements.progressLabel.textContent = label;
        elements.progressElapsed.textContent = state.activeTurn ? `(${formatSessionProgressElapsed(now - startedAt)})` : '';
        renderBackgroundTaskProgress(now);
    }
    function renderBackgroundTaskProgress(now) {
        const tasks = elements.progress.hidden ? [] : state.runtimeStatus?.backgroundTaskDetails || [];
        elements.backgroundTasks.hidden = !tasks.length;
        const taskIDs = [...elements.backgroundTasks.children].map(item => item.dataset.taskId);
        if (taskIDs.length !== tasks.length || tasks.some((task, index) => task.id !== taskIDs[index])) {
            elements.backgroundTasks.replaceChildren();
            for (const task of tasks) {
                const item = document.createElement('li');
                item.dataset.taskId = task.id;
                const name = document.createElement('span');
                name.className = 'background-task-name';
                const elapsed = document.createElement('span');
                elapsed.className = 'background-task-elapsed';
                item.append(name, elapsed);
                elements.backgroundTasks.append(item);
            }
        }
        for (const [index, task] of tasks.entries()) {
            const item = elements.backgroundTasks.children[index];
            const name = item.querySelector('.background-task-name');
            const label = backgroundTaskName(task);
            if (name.textContent !== label) {
                name.textContent = label;
                name.title = label;
            }
            const elapsed = item.querySelector('.background-task-elapsed');
            const startedAt = Date.parse(task.startedAt);
            const duration = Number.isNaN(startedAt) ? '' : `(${formatSessionProgressElapsed(now - startedAt)})`;
            if (elapsed.textContent !== duration)
                elapsed.textContent = duration;
        }
    }
    function backgroundTaskName(task) {
        return task.description || `Background task ${task.id}`;
    }
    function announceBackgroundTaskChanges(previousTasks, tasks) {
        const session = state.selected;
        if (state.replayingHistory || !session || session.phase !== 'Ready' || session.resetting || session.userSuspended)
            return;
        const previousIDs = new Set(previousTasks.map(task => task.id));
        const taskIDs = new Set(tasks.map(task => task.id));
        const messages = [
            ...tasks.filter(task => !previousIDs.has(task.id)).map(task => `Background task started: ${backgroundTaskName(task)}`),
            ...previousTasks.filter(task => !taskIDs.has(task.id)).map(task => `Background task finished: ${backgroundTaskName(task)}`),
        ];
        if (messages.length)
            elements.backgroundTaskStatus.textContent = messages.join('. ');
    }
    function refreshSessionProgress() {
        const session = state.selected;
        if (session && (session.phase !== 'Ready' || session.resetting || session.userSuspended)) {
            const activity = {
                activeTurn: false,
                activeTurnID: '',
                activeTurnStartedAt: 0,
                waitingForInput: false,
                interrupting: false,
                runtimeStatus: state.runtimeStatus ? { ...state.runtimeStatus, backgroundTasks: undefined, backgroundTaskDetails: undefined } : null,
            };
            Object.assign(state, activity);
            if (state.currentView)
                Object.assign(state.currentView, activity);
        }
        if (state.progressTimer !== null) {
            window.clearInterval(state.progressTimer);
            state.progressTimer = null;
        }
        renderSessionProgress();
        const timedBackgroundTask = state.runtimeStatus?.backgroundTaskDetails?.some(task => !Number.isNaN(Date.parse(task.startedAt)));
        if (!elements.progress.hidden && (state.activeTurn || timedBackgroundTask)) {
            state.progressTimer = window.setInterval(() => renderSessionProgress(), 1000);
        }
    }
    function sessionRuntimePath(workingDir = '', homeDir = '') {
        const home = homeDir.replace(/\/$/, '');
        if (!home)
            return workingDir;
        if (workingDir === home)
            return '~';
        if (workingDir.startsWith(`${home}/`))
            return `~/${workingDir.slice(home.length + 1)}`;
        return workingDir;
    }
    function sessionRuntimeContextUsedPercent(usage) {
        const baselineTokens = 12000;
        if (usage.contextWindow <= baselineTokens)
            return 100;
        const effectiveWindow = usage.contextWindow - baselineTokens;
        const used = Math.max(0, (Number(usage.contextTokens) || 0) - baselineTokens);
        return Math.min(100, Math.round(used * 100 / effectiveWindow));
    }
    function formatSessionRuntimeTokens(value) {
        const tokens = Math.max(0, Number(value) || 0);
        if (tokens < 1000)
            return String(tokens);
        let scaled = tokens / 1000;
        let suffix = 'K';
        if (tokens >= 1e12) {
            scaled = tokens / 1e12;
            suffix = 'T';
        }
        else if (tokens >= 1e9) {
            scaled = tokens / 1e9;
            suffix = 'B';
        }
        else if (tokens >= 1e6) {
            scaled = tokens / 1e6;
            suffix = 'M';
        }
        const decimals = scaled < 10 ? 2 : scaled < 100 ? 1 : 0;
        return `${Number(scaled.toFixed(decimals))}${suffix}`;
    }
    function sessionRuntimeStatusText(status, displayName = '') {
        if (!status)
            return '';
        const parts = [];
        const add = (value) => { if (value)
            parts.push(value); };
        add(displayName || status.sessionName);
        add(status.agentType);
        add(`${status.model || ''} ${status.effort || ''}`.trim());
        add(sessionRuntimePath(status.workingDir, status.homeDir));
        add(status.branch);
        if (status.pullRequestNumber && status.pullRequestNumber > 0)
            add(`PR #${status.pullRequestNumber}`);
        if (status.usage && status.usage.contextWindow > 0) {
            add(`Context ${sessionRuntimeContextUsedPercent(status.usage)}% used`);
        }
        if (status.weeklyLimit) {
            const remaining = 100 - Math.min(100, Math.max(0, status.weeklyLimit.usedPercent));
            add(`weekly ${remaining}% left`);
        }
        if (status.usage) {
            add(`${formatSessionRuntimeTokens(status.usage.inputTokens)} in`);
            add(`${formatSessionRuntimeTokens(status.usage.outputTokens)} out`);
        }
        return parts.join(' · ');
    }
    function renderRuntimeStatus() {
        const text = sessionRuntimeStatusText(state.runtimeStatus, sessionDisplayName(state.selected));
        elements.runtimeStatus.textContent = text;
        elements.runtimeStatus.title = text;
        elements.runtimeStatus.hidden = !text;
    }
    function savePromptDraft(session) {
        if (!session)
            return;
        if (elements.input.value) {
            state.promptDrafts.set(conversationDraftKey(session), elements.input.value);
        }
        else {
            state.promptDrafts.delete(conversationDraftKey(session));
        }
    }
    function restorePromptDraft(session) {
        elements.input.value = session ? state.promptDrafts.get(conversationDraftKey(session)) || '' : '';
        resizeComposer();
    }
    function clearPromptDraft(session) {
        if (!session)
            return;
        state.promptDrafts.delete(conversationDraftKey(session));
        if (state.selected && conversationDraftKey(state.selected) === conversationDraftKey(session)) {
            elements.input.value = '';
            resizeComposer();
            updateComposerAction();
        }
    }
    function clearAttachmentDraft(session) {
        if (!session)
            return;
        state.attachmentDrafts.delete(conversationDraftKey(session));
        if (state.selected && conversationDraftKey(state.selected) === conversationDraftKey(session))
            renderPendingAttachments();
    }
    function providerLabel(provider) {
        if (provider === 'copilot')
            return 'GitHub Copilot';
        return provider === 'claude-code' ? 'Claude Code' : provider === 'codex' ? 'Codex' : provider === 'opencode' ? 'OpenCode' : provider;
    }
    function providerInitials(provider) {
        if (provider === 'copilot')
            return 'GH';
        return provider === 'claude-code' ? 'CC' : provider === 'codex' ? 'CX' : provider === 'opencode' ? 'OC' : 'AI';
    }
    function sessionDisplayStatus(session) {
        if (session.resetting)
            return 'Resetting';
        if (session.phase !== 'Ready')
            return session.phase || 'Pending';
        if (session.waitingForInput)
            return 'Waiting for input';
        if (session.active === true)
            return 'Active';
        if (session.active === false)
            return 'Idle';
        return session.phase;
    }
    function parseSessionTimestamp(value) {
        const milliseconds = Date.parse(value || '');
        return Number.isNaN(milliseconds) ? null : new Date(milliseconds);
    }
    function sessionTimestamp(session) {
        const lastActivity = parseSessionTimestamp(session.lastActivityAt);
        if (lastActivity)
            return { date: lastActivity, activity: true };
        const created = parseSessionTimestamp(session.createdAt);
        return created ? { date: created, activity: false } : null;
    }
    function formatSessionRecency(session, compact = false, now = Date.now()) {
        const timestamp = sessionTimestamp(session);
        if (!timestamp)
            return '';
        const elapsed = Math.max(0, now - timestamp.date.getTime());
        const minutes = Math.floor(elapsed / 60000);
        let value;
        if (minutes < 1) {
            value = compact ? 'Now' : 'just now';
        }
        else if (minutes < 60) {
            value = compact ? `${minutes}m` : `${minutes} minute${minutes === 1 ? '' : 's'} ago`;
        }
        else {
            const hours = Math.floor(minutes / 60);
            if (hours < 24) {
                value = compact ? `${hours}h` : `${hours} hour${hours === 1 ? '' : 's'} ago`;
            }
            else {
                const days = Math.floor(hours / 24);
                if (days < 7) {
                    value = compact ? `${days}d` : `${days} day${days === 1 ? '' : 's'} ago`;
                }
                else {
                    const currentYear = new Date(now).getFullYear();
                    value = new Intl.DateTimeFormat(undefined, {
                        month: 'short',
                        day: 'numeric',
                        ...(timestamp.date.getFullYear() === currentYear ? {} : { year: 'numeric' }),
                    }).format(timestamp.date);
                }
            }
        }
        if (compact)
            return value;
        return `${timestamp.activity ? 'Last active' : 'Created'} ${value}`;
    }
    function createSessionTimestamp(session, compact, className) {
        const timestamp = sessionTimestamp(session);
        const label = formatSessionRecency(session, compact);
        if (!timestamp || !label)
            return null;
        const element = document.createElement('time');
        element.className = className;
        element.dateTime = timestamp.date.toISOString();
        element.textContent = label;
        const exact = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'long' }).format(timestamp.date);
        const exactLabel = `${timestamp.activity ? 'Last active' : 'Created'} ${exact}`;
        element.title = exactLabel;
        element.setAttribute('aria-label', exactLabel);
        return element;
    }
    function safeHTTPURL(value) {
        if (!value)
            return null;
        try {
            const url = new URL(value, window.location.origin);
            return url.protocol === 'http:' || url.protocol === 'https:' ? url : null;
        }
        catch (_) {
            return null;
        }
    }
    function pullRequestLabel(url) {
        const match = url.pathname.match(/\/pull\/(\d+)(?:\/|$)/);
        return match ? `PR #${match[1]}` : 'Pull request';
    }
    function sessionPRState(value) {
        return value && ['Draft', 'Open', 'Queued', 'Merged', 'Closed'].includes(value) ? value : '';
    }
    function sessionPRChecks(checks) {
        if (!checks || !Number.isInteger(checks.completed) || !Number.isInteger(checks.total) || checks.total < 1)
            return null;
        if (!['Pending', 'Success', 'Failure'].includes(checks.state))
            return null;
        const completed = Math.max(0, Math.min(checks.completed, checks.total));
        const labels = {
            Pending: `Checks ${completed}/${checks.total}`,
            Success: 'Checks passed',
            Failure: 'Checks failed',
        };
        return { state: checks.state.toLowerCase(), label: labels[checks.state] };
    }
    function createPullRequestLink(pullRequest, className) {
        const url = safeHTTPURL(pullRequest?.url);
        if (!pullRequest || !url)
            return null;
        const link = document.createElement('a');
        link.className = `pull-request-link ${className}`;
        link.href = url.href;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        const state = sessionPRState(pullRequest.state);
        link.textContent = state ? `${pullRequestLabel(url)} · ${state}` : pullRequestLabel(url);
        if (state)
            link.dataset.state = state.toLowerCase();
        const checks = sessionPRChecks(pullRequest.checks);
        if (checks) {
            const checkStatus = document.createElement('span');
            checkStatus.className = 'pull-request-checks';
            checkStatus.dataset.state = checks.state;
            checkStatus.textContent = `· ${checks.label}`;
            link.append(checkStatus);
        }
        link.title = checks ? `${pullRequest.url} · ${checks.label}` : pullRequest.url;
        return link;
    }
    function sessionRelationships(sessions) {
        const graph = new dagre.graphlib.Graph();
        const byUID = new Map();
        for (const session of sessions) {
            const key = sessionViewKey(session);
            graph.setNode(key, session);
            if (session.uid)
                byUID.set(session.uid, key);
        }
        for (const session of sessions) {
            const manager = session.managerUID && byUID.get(session.managerUID);
            const worker = sessionViewKey(session);
            if (manager && manager !== worker)
                graph.setEdge(manager, worker);
        }
        // Each worker has at most one manager, so its incoming edge belongs to the cycle.
        for (const cycle of dagre.graphlib.alg.findCycles(graph)) {
            for (const key of cycle)
                graph.removeEdge(graph.inEdges(key)[0]);
        }
        return graph;
    }
    function sessionGraphStatus(session) {
        const status = sessionDisplayStatus(session);
        if (sessionAttentionLabel(session) === 'Input requested')
            return 'Waiting for input';
        if (session.lastNotification?.type === 'TurnFailed' && ['Idle', 'Ready', 'Suspended'].includes(status))
            return 'Last turn failed';
        return status;
    }
    function sessionGraphUsage(usage) {
        const tokens = (value) => value == null ? '—' : value.toLocaleString();
        const cost = usage?.costUSD ? `$${usage.costUSD}` : '—';
        return `Tokens ${tokens(usage?.inputTokens)} in / ${tokens(usage?.outputTokens)} out · Cost ${cost}`;
    }
    function sessionGraphPullRequest(pr) {
        if (typeof pr?.url !== 'string' || !/^https?:\/\/[^/\\\s][^\\\s]*$/i.test(pr.url))
            return;
        const url = safeHTTPURL(pr.url);
        if (!url || url.username || url.password)
            return;
        const match = url.pathname.match(/^\/([\w.-]+)\/([\w.-]+)\/pull\/([1-9]\d*)\/?$/);
        if (!match || !Number.isSafeInteger(Number(match[3])))
            return;
        return { ...pr, owner: match[1], repository: match[2], number: match[3] };
    }
    function sessionGraphRates(sessions, now) {
        const samples = sessions.map(({ createdAt, usage }) => {
            const hours = (now - Date.parse(createdAt || '')) / 3600000;
            const { costUSD, inputTokens, outputTokens } = usage || {};
            const cost = costUSD && /^\d+(\.\d+)?$/.test(costUSD) ? Number(costUSD) : NaN;
            const tokens = inputTokens != null && outputTokens != null ? inputTokens + outputTokens : NaN;
            return { hours, cost, tokens };
        });
        const comparable = samples.filter(sample => sample.hours > 0);
        const dollars = comparable.length > 0 && comparable.every(sample => Number.isFinite(sample.cost));
        const unit = dollars ? 'USD/hour' : 'tokens/hour';
        const rateFormat = new Intl.NumberFormat(dollars ? undefined : 'en-US', {
            notation: dollars ? 'standard' : 'compact',
            maximumSignificantDigits: 3,
        });
        const rates = samples.map(({ hours, cost, tokens }) => hours > 0 ? (dollars ? cost : tokens) / hours : NaN);
        const max = rates.reduce((peak, rate) => Number.isFinite(rate) ? Math.max(peak, rate) : peak, 0);
        const nodes = new Map(sessions.map((session, index) => {
            const rate = rates[index];
            const known = Number.isFinite(rate) && rate >= 0;
            // Interpolate area so even zero usage leaves room for the icon.
            const diameter = known ? Math.sqrt(36 ** 2 + (72 ** 2 - 36 ** 2) * (max ? rate / max : 0)) : 44;
            const label = known ? `${rateFormat.format(rate)} ${unit}` : 'Rate unavailable';
            return [session, { diameter, known, label, pullRequest: sessionGraphPullRequest(session.pullRequest) }];
        }));
        return { unit, nodes };
    }
    function validSessionCounts(data) {
        if (!Array.isArray(data?.uids) || !Array.isArray(data.pairs))
            return false;
        const covered = new Set(data.uids);
        if (covered.size !== data.uids.length || !data.uids.every(uid => typeof uid === 'string' && uid))
            return false;
        const seen = new Set();
        for (const pair of data.pairs) {
            if (!pair || !covered.has(pair.sender) || !covered.has(pair.recipient) || pair.sender === pair.recipient
                || !Number.isSafeInteger(pair.count) || pair.count <= 0)
                return false;
            const key = JSON.stringify([pair.sender, pair.recipient]);
            if (seen.has(key))
                return false;
            seen.add(key);
        }
        return true;
    }
    let sessionFlows;
    let sessionFlowCooldown;
    function clearSessionFlows() {
        sessionFlows?.controller.abort();
        sessionFlows = undefined;
        elements.sessionGraphRefresh.disabled = false;
    }
    async function refreshSessionFlows({ manual = false } = {}) {
        const { namespace } = state;
        if (state.consoleView !== 'sessionGraph' || !namespace || elements.sessionGraphRefresh.disabled)
            return;
        const controller = new AbortController();
        const snapshot = { controller, status: 'Loading Agora deliveries…' };
        sessionFlows = snapshot;
        elements.sessionGraphRefresh.disabled = true;
        if (manual)
            renderSessionGraph();
        // The server limits snapshot starts to one per ten seconds. Delay a quick return without retaining private counts.
        const delay = !manual && sessionFlowCooldown?.namespace === namespace ? sessionFlowCooldown.until - Date.now() : 0;
        if (delay > 0) {
            await new Promise(resolve => {
                const timer = setTimeout(resolve, delay);
                controller.signal.addEventListener('abort', () => {
                    clearTimeout(timer);
                    resolve();
                }, { once: true });
            });
            if (sessionFlows !== snapshot)
                return;
        }
        const timeout = setTimeout(() => controller.abort(), 25000);
        try {
            const response = await fetch(`/api/session-message-counts/${encodeURIComponent(namespace)}`, { signal: controller.signal, cache: 'no-store' });
            const counts = response.ok ? await response.json() : null;
            if (validSessionCounts(counts)) {
                snapshot.counts = { ...counts, capturedAt: Date.now() };
                snapshot.status = '';
            }
            else {
                snapshot.status = response.status === 429 ? 'Agora busy. Wait a few seconds and refresh.' : 'Agora counts unavailable';
            }
        }
        catch {
            snapshot.status = 'Agora counts unavailable';
        }
        finally {
            clearTimeout(timeout);
        }
        if (sessionFlows !== snapshot)
            return;
        if (snapshot.counts)
            sessionFlowCooldown = { namespace, until: snapshot.counts.capturedAt + 10000 };
        elements.sessionGraphRefresh.disabled = false;
        renderSessionGraph();
    }
    let inspectedSession = '';
    function inspectSessionNode(session, metrics) {
        inspectedSession = sessionViewKey(session);
        for (const node of elements.sessionGraph.querySelectorAll('button')) {
            node.setAttribute('aria-pressed', String(node.dataset.node === inspectedSession));
        }
        const details = elements.sessionGraphDetails;
        const active = document.activeElement;
        const focusArtifacts = active?.id === 'session-graph-artifacts';
        const focusedLink = !focusArtifacts && active && details.contains(active) && active.className;
        const info = document.createElement('div');
        const title = document.createElement('strong');
        const label = sessionDisplayName(session);
        title.textContent = label === session.name ? label : `${label} (${session.name})`;
        const meta = document.createElement('div');
        const status = sessionGraphStatus(session);
        meta.textContent = [providerLabel(session.provider), status, status === 'Last turn failed' && session.phase === 'Suspended' ? session.phase : '',
            formatSessionRecency(session), metrics.label].filter(Boolean).join(' · ');
        const usage = document.createElement('div');
        usage.textContent = sessionGraphUsage(session.usage);
        usage.title = 'Input and output tokens and provider-reported cost in USD. A dash means unavailable.';
        info.append(title, meta, usage);
        if (metrics.deliveries) {
            const deliveries = document.createElement('div');
            deliveries.textContent = metrics.deliveries;
            info.append(deliveries);
        }
        const open = document.createElement('a');
        open.className = 'secondary-button';
        open.href = sessionPagePath(session);
        open.textContent = 'Open chat';
        open.setAttribute('aria-label', `Open chat for ${session.name}`);
        open.addEventListener('click', event => {
            if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
                return;
            event.preventDefault();
            selectSession(session, true, { subsessionID: '' });
            setConsoleView('sessions');
        });
        details.replaceChildren(info);
        const pr = createPullRequestLink(metrics.pullRequest, 'session-graph-pr');
        if (pr)
            details.append(pr);
        if (artifactEndpoint(session)) {
            const artifacts = document.createElement('button');
            artifacts.type = 'button';
            artifacts.id = 'session-graph-artifacts';
            artifacts.className = 'secondary-button';
            artifacts.textContent = 'Artifacts';
            artifacts.setAttribute('aria-label', `Artifacts for ${session.name}`);
            artifacts.setAttribute('aria-haspopup', 'dialog');
            artifacts.addEventListener('click', () => openArtifactDialog(session));
            details.append(artifacts);
            if (focusArtifacts)
                artifacts.focus({ preventScroll: true });
        }
        details.append(open);
        if (focusedLink)
            (Array.from(details.querySelectorAll('a')).find(link => link.className === focusedLink) || open).focus({ preventScroll: true });
    }
    function sessionNodePullRequest(session, pr) {
        const link = createPullRequestLink(pr, 'session-node-pr');
        link.dataset.node = sessionViewKey(session);
        link.draggable = false;
        const label = [`PR #${pr.number}`, sessionPRState(pr.state), sessionPRChecks(pr.checks)?.label].filter(Boolean).join(' · ');
        link.setAttribute('aria-label', `${pr.owner}/${pr.repository} ${label} for ${sessionDisplayName(session)}`);
        link.title = `${label}\n${pr.url}`;
        const owner = document.createElement('span');
        owner.textContent = pr.owner;
        const repository = document.createElement('span');
        repository.textContent = pr.repository;
        const number = document.createElement('span');
        number.textContent = `#${pr.number}`;
        link.replaceChildren(owner, '/', repository, number);
        link.addEventListener('click', event => {
            if (event.detail && sessionCamera.dragged)
                event.preventDefault();
        });
        return link;
    }
    function sessionGraphNode(session, metrics, manager, parent) {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'session-node';
        button.dataset.node = sessionViewKey(session);
        const status = sessionGraphStatus(session);
        button.dataset.status = status === 'Last turn failed' ? 'Failed' : status;
        const name = document.createElement('strong');
        name.textContent = sessionDisplayName(session);
        const activity = document.createElement('span');
        activity.textContent = [status, formatSessionRecency(session, true)].filter(Boolean).join(' · ');
        const rate = document.createElement('span');
        rate.textContent = metrics.label;
        button.dataset.rate = metrics.known ? 'known' : 'unknown';
        const icon = graphSVG('svg', { viewBox: '0 0 24 24', width: metrics.diameter, height: metrics.diameter, 'aria-hidden': 'true' });
        icon.append(graphSVG('path', { d: manager
                ? 'M9 2h6v6H9zM2 16h6v6H2zM16 16h6v6h-6zM12 8v4M5 16v-4h14v4'
                : 'M4 6l6 6-6 6M13 18h7' }));
        button.title = [session.name, parent && `Manager: ${parent.name}`, metrics.label, sessionGraphUsage(session.usage), metrics.deliveries].filter(Boolean).join('\n');
        button.setAttribute('aria-label', [name.textContent, activity.textContent, parent && 'managed by ' + parent.name, metrics.label, metrics.deliveries].filter(Boolean).join(', '));
        button.append(icon, name, activity, rate);
        button.addEventListener('click', event => {
            if (!event.detail || !sessionCamera.dragged)
                inspectSessionNode(session, metrics);
        });
        return button;
    }
    const sessionCamera = { x: 0, y: 0, scale: 1, width: 0, height: 0, dragged: false, restoringFocus: false, automatic: true };
    function moveSessionGraph(x, y, scale = sessionCamera.scale) {
        Object.assign(sessionCamera, { x, y, scale, automatic: false });
        elements.sessionGraphContent.setAttribute('transform', `translate(${x} ${y}) scale(${scale})`);
        elements.sessionGraphZoom.textContent = `${Math.round(scale * 100)}%`;
    }
    function fitSessionGraph(root) {
        const { clientWidth, clientHeight } = elements.sessionGraph;
        const { width, height } = sessionCamera;
        if (!width || !height)
            return;
        const fit = Math.min(1, clientWidth / width, clientHeight / height);
        const scale = root ? Math.max(0.88, fit) : fit;
        // Keep the largest team's manager in view when the full graph would be too small to read.
        function offset(viewport, size, center) {
            const space = viewport - size * scale;
            return space >= 0 || center === undefined ? space / 2 : Math.max(space, Math.min(0, viewport / 2 - center * scale));
        }
        moveSessionGraph(offset(clientWidth, width, root?.x), offset(clientHeight, height, root?.y), scale);
        sessionCamera.automatic = Boolean(root);
    }
    function zoomSessionGraph(factor, x = elements.sessionGraph.clientWidth / 2, y = elements.sessionGraph.clientHeight / 2) {
        const camera = sessionCamera;
        const scale = Math.min(3, Math.max(Math.min(camera.scale, 0.2), camera.scale * factor));
        const ratio = scale / camera.scale;
        moveSessionGraph(x + (camera.x - x) * ratio, y + (camera.y - y) * ratio, scale);
    }
    function bindSessionGraph() {
        const graph = elements.sessionGraph;
        elements.sessionGraphRefresh.addEventListener('click', () => refreshSessionFlows({ manual: true }));
        const pointers = new Map();
        function gesture() {
            const [a, b = a] = pointers.values();
            const bounds = graph.getBoundingClientRect();
            return { x: (a.clientX + b.clientX) / 2 - bounds.left, y: (a.clientY + b.clientY) / 2 - bounds.top,
                distance: Math.hypot(b.clientX - a.clientX, b.clientY - a.clientY) };
        }
        graph.addEventListener('pointerdown', event => {
            if (event.button !== 0)
                return;
            sessionCamera.dragged = pointers.size > 0;
            pointers.set(event.pointerId, event);
            (event.target.closest('button, a') || graph).setPointerCapture(event.pointerId);
        });
        graph.addEventListener('pointermove', event => {
            const previous = pointers.get(event.pointerId);
            if (!previous)
                return;
            if (!sessionCamera.dragged && Math.hypot(event.clientX - previous.clientX, event.clientY - previous.clientY) < 3)
                return;
            const before = gesture();
            pointers.set(event.pointerId, event);
            const after = gesture();
            const dx = after.x - before.x, dy = after.y - before.y;
            sessionCamera.dragged = true;
            moveSessionGraph(sessionCamera.x + dx, sessionCamera.y + dy);
            if (before.distance && after.distance)
                zoomSessionGraph(after.distance / before.distance, after.x, after.y);
        });
        // A refresh can remove the capturing node, sending lostpointercapture to the document.
        const release = (event) => pointers.delete(event.pointerId);
        document.addEventListener('lostpointercapture', release, true);
        document.addEventListener('pointerup', release, true);
        document.addEventListener('pointercancel', release, true);
        graph.addEventListener('wheel', event => {
            event.preventDefault();
            const rect = graph.getBoundingClientRect();
            zoomSessionGraph(Math.exp(-event.deltaY * 0.002), event.clientX - rect.left, event.clientY - rect.top);
        }, { passive: false });
        graph.addEventListener('keydown', event => {
            if (event.ctrlKey || event.metaKey || event.altKey)
                return;
            const { x, y } = sessionCamera;
            switch (event.key) {
                case 'ArrowUp':
                    moveSessionGraph(x, y + 60);
                    break;
                case 'ArrowDown':
                    moveSessionGraph(x, y - 60);
                    break;
                case 'ArrowLeft':
                    moveSessionGraph(x + 60, y);
                    break;
                case 'ArrowRight':
                    moveSessionGraph(x - 60, y);
                    break;
                case '+':
                case '=':
                    zoomSessionGraph(1.25);
                    break;
                case '-':
                    zoomSessionGraph(0.8);
                    break;
                case '0':
                    fitSessionGraph();
                    break;
                default: return;
            }
            event.preventDefault();
        });
        graph.addEventListener('focusin', event => {
            const node = event.target;
            if (!node.dataset.node || pointers.size || sessionCamera.restoringFocus)
                return;
            const bounds = graph.getBoundingClientRect(), box = node.getBoundingClientRect();
            if (box.left < bounds.left || box.right > bounds.right || box.top < bounds.top || box.bottom > bounds.bottom) {
                moveSessionGraph(sessionCamera.x + bounds.left - box.left + (bounds.width - box.width) / 2, sessionCamera.y + bounds.top - box.top + (bounds.height - box.height) / 2);
            }
        });
        requiredElement('#session-zoom-in').addEventListener('click', () => zoomSessionGraph(1.25));
        requiredElement('#session-zoom-out').addEventListener('click', () => zoomSessionGraph(0.8));
        requiredElement('#session-zoom-fit').addEventListener('click', () => fitSessionGraph());
        new ResizeObserver(() => {
            if (state.consoleView === 'sessionGraph')
                renderSessionGraph();
        }).observe(graph);
    }
    function sessionFlowRate(sender, recipient, count, capturedAt) {
        const start = Math.max(Date.parse(sender.createdAt || ''), Date.parse(recipient.createdAt || ''));
        const hours = (capturedAt - start) / 3600000;
        return hours > 0 ? count / hours : undefined;
    }
    function sessionGraphLayout(graph, metrics, width) {
        const layout = new dagre.graphlib.Graph({ multigraph: true });
        const coverage = elements.sessionGraphCoverage;
        coverage.textContent = sessionFlows?.status || '';
        const counts = sessionFlows?.counts;
        const byUID = new Map();
        for (const key of graph.nodes()) {
            const session = graph.node(key);
            if (session.uid)
                byUID.set(session.uid, key);
            const { diameter, pullRequest } = metrics.get(session);
            layout.setNode(key, { width, height: 70 + diameter + (pullRequest ? 32 : 0), diameter });
        }
        for (const edge of graph.edges())
            layout.setEdge(edge, { weight: 10 });
        let maxRate = 0;
        if (!counts)
            return { layout, maxRate };
        const covered = new Map(counts.uids.filter(uid => byUID.has(uid)).map(uid => [uid, { sent: 0, received: 0 }]));
        // Route both directions in parallel lanes without letting message cycles invert the reporting hierarchy.
        const order = new Map(dagre.graphlib.alg.topsort(graph).map((key, index) => [key, index]));
        let total = 0;
        for (const { sender, recipient, count } of counts.pairs) {
            const from = byUID.get(sender), to = byUID.get(recipient);
            if (!from || !to)
                continue;
            total += count;
            covered.get(sender).sent += count;
            covered.get(recipient).received += count;
            const rate = sessionFlowRate(graph.node(from), graph.node(to), count, counts.capturedAt);
            if (rate !== undefined)
                maxRate = Math.max(maxRate, rate);
            const hourly = rate?.toLocaleString(undefined, { notation: 'compact', maximumSignificantDigits: 3 }) ?? '—';
            const reverse = order.get(from) > order.get(to);
            layout.setEdge(reverse ? to : from, reverse ? from : to, {
                width: Math.max(String(count).length * 9, (hourly.length + 2) * 7) + 14, height: 36,
                labelpos: 'c', count, rate, hourly, reverse,
            }, reverse ? 'reverse' : 'forward');
        }
        const partial = covered.size < graph.nodeCount();
        coverage.textContent = covered.size < 2 ? `Agora counts unavailable · ${covered.size}/${graph.nodeCount()} Sessions covered`
            : `Agora · ${total} retained deliveries · ${partial ? `Partial coverage (${covered.size}/${graph.nodeCount()} Sessions)` : 'All visible Sessions covered'}`;
        for (const [session, node] of metrics) {
            const stats = session.uid && covered.get(session.uid);
            node.deliveries = stats && covered.size > 1
                ? `Agora · ${stats.sent} sent · ${stats.received} received${partial ? ' (covered Sessions only)' : ''}`
                : 'Agora counts unavailable';
        }
        elements.sessionGraphFlowKey.hidden = !total;
        return { layout, maxRate };
    }
    function sessionEdgePath(layout, edge) {
        const { points, reverse, count } = layout.edge(edge);
        const from = layout.node(edge.v), to = layout.node(edge.w);
        // Use Dagre's lane order so parallel arrowheads stay distinct and match their labels.
        const parallel = layout.outEdges(edge.v, edge.w);
        parallel.sort((a, b) => layout.edge(a).points[1].y - layout.edge(b).points[1].y);
        const lane = (parallel.findIndex(item => item.name === edge.name) - (parallel.length - 1) / 2) * 14;
        // Leave each circle horizontally until clear of the caption, even for very tall teams.
        function side(node, direction) {
            const y = node.y - node.height / 2 + 8 + node.diameter / 2 + lane;
            return [{ x: node.x + direction * (node.diameter / 2 + 7), y }, { x: node.x + direction * node.width / 2, y }];
        }
        const via = count || parallel.length > 1 || points.length > 3 ? points.slice(1, -1) : [];
        const route = [...side(from, 1), ...via, ...side(to, -1).reverse()];
        if (reverse)
            route.reverse();
        // Interpolate between waypoints without overshooting into neighboring nodes.
        let path = `M${route[0].x},${route[0].y}`;
        for (let i = 1; i < route.length; i++) {
            const a = route[i - 1], b = route[i];
            const mid = (a.x + b.x) / 2;
            path += ` C${mid} ${a.y} ${mid} ${b.y} ${b.x} ${b.y}`;
        }
        return path;
    }
    function drawSessionGraph(graph, metrics) {
        const content = elements.sessionGraphContent;
        const active = document.activeElement;
        content.replaceChildren();
        const available = elements.sessionGraph.clientWidth;
        const narrow = available < 560;
        // Leave room for the gap and margins between two columns on a phone.
        const width = narrow ? Math.min(154, Math.max(120, (available - 56) / 2)) : 192;
        const { layout: connections, maxRate } = sessionGraphLayout(graph, metrics, width);
        let x = 0, y = 0, rowHeight = 0, totalWidth = 0, totalHeight = 0, rowStart = 0;
        let root;
        // Message flows can connect separate reporting trees. Frame the largest team first.
        const components = dagre.graphlib.alg.components(connections).map(keys => {
            const teams = keys.filter(key => !graph.inEdges(key)?.length)
                .map(key => ({ key, size: dagre.graphlib.alg.preorder(graph, key).length }));
            teams.sort((a, b) => b.size - a.size);
            return { keys, largest: teams[0] };
        });
        components.sort((a, b) => b.largest.size - a.largest.size || b.keys.length - a.keys.length);
        for (const { keys, largest } of components) {
            const layout = new dagre.graphlib.Graph({ multigraph: true });
            layout.setGraph({ rankdir: 'LR', nodesep: narrow ? 14 : 20, ranksep: narrow ? 28 : 80, edgesep: 30, marginx: narrow ? 6 : 12, marginy: narrow ? 8 : 12 });
            for (const key of keys) {
                layout.setNode(key, connections.node(key));
                for (const edge of connections.outEdges(key) || [])
                    layout.setEdge(edge, connections.edge(edge));
            }
            dagre.layout(layout);
            root ??= layout.node(largest.key);
            const size = layout.graph();
            // Pack detached Sessions beside a tall team, near its manager.
            if (!narrow && !y && keys.length === 1 && !rowStart && rowHeight > elements.sessionGraph.clientHeight && x + size.width <= available) {
                rowStart = x;
                y = Math.max(0, root.y - elements.sessionGraph.clientHeight / 2);
                rowHeight = 0;
            }
            if (x && x + size.width > available) {
                y += rowHeight;
                x = rowStart;
                rowHeight = 0;
            }
            const team = graphSVG('g', { transform: `translate(${x} ${y})` });
            const labels = graphSVG('g');
            for (const edge of layout.edges()) {
                const { count, rate, hourly, reverse, x, y, width, height } = layout.edge(edge);
                const from = reverse ? edge.w : edge.v, to = reverse ? edge.v : edge.w;
                const path = graphSVG('path', { class: count ? 'session-flow' : 'session-edge', 'data-source': from, 'data-target': to,
                    d: sessionEdgePath(layout, edge),
                    'marker-end': count ? 'url(#flow-arrow)' : 'url(#session-arrow)' });
                team.append(path);
                if (count) {
                    path.setAttribute('stroke-width', String(rate === undefined ? 2 : 1.5 + 4.5 * rate / maxRate));
                    const average = rate === undefined ? 'hourly rate unavailable' : `${hourly} per hour on average`;
                    const label = graphSVG('text', { class: 'session-flow-count', x, y: y - 2, 'text-anchor': 'middle', role: 'img',
                        'aria-label': `${graph.node(from).name} to ${graph.node(to).name}: ${count} retained Agora deliveries, ${average}` });
                    label.textContent = String(count);
                    const rateLabel = graphSVG('tspan', { x, dy: 15 });
                    rateLabel.textContent = `${hourly}/h`;
                    label.append(rateLabel);
                    labels.append(graphSVG('rect', { class: 'session-flow-label', x: x - width / 2, y: y - height / 2, width, height, rx: 8 }), label);
                }
            }
            team.append(labels);
            for (const key of keys) {
                const node = layout.node(key);
                const height = node.height;
                const object = graphSVG('foreignObject', { x: node.x - width / 2, y: node.y - height / 2, width, height });
                const [parent] = graph.predecessors(key) || [];
                const session = graph.node(key);
                const data = metrics.get(session);
                object.append(sessionGraphNode(session, data, Boolean(graph.outEdges(key)?.length), parent && graph.node(parent)));
                if (data.pullRequest)
                    object.append(sessionNodePullRequest(session, data.pullRequest));
                team.append(object);
            }
            content.append(team);
            x += size.width;
            rowHeight = Math.max(rowHeight, size.height);
            totalWidth = Math.max(totalWidth, x);
            totalHeight = Math.max(totalHeight, y + rowHeight);
        }
        sessionCamera.width = totalWidth;
        sessionCamera.height = totalHeight;
        if (active?.dataset.node) {
            sessionCamera.restoringFocus = true;
            const sameNode = (node) => node.dataset.node === active.dataset.node;
            const link = active.tagName.toLowerCase() === 'a' && Array.from(content.querySelectorAll('a')).find(sameNode);
            (link || Array.from(content.querySelectorAll('button')).find(sameNode))?.focus({ preventScroll: true });
            sessionCamera.restoringFocus = false;
        }
        return root;
    }
    let sessionGraphSignature = '';
    let sessionGraphScope = '';
    function renderSessionGraph() {
        const { sessionGraph: canvas, sessionGraphTeam: scope } = elements;
        const search = state.sessionSearch;
        const namespaceSessions = state.sessions.filter(session => session.namespace === state.namespace);
        const sessions = namespaceSessions.filter(session => !search || search.matches.get(sessionViewKey(session))?.length);
        // Keep nodes in place when activity changes the order of the Session list.
        sessions.sort((a, b) => a.name.localeCompare(b.name));
        const current = elements.sessionGraphCurrent.checked;
        const filters = [state.namespace, current, Boolean(search), canvas.clientWidth];
        const now = Date.now();
        const signature = JSON.stringify([filters, scope.value, sessions, namespaceSessions.length, search?.pending, sessionFlows?.status, Math.floor(now / 60000)]);
        if (signature === sessionGraphSignature)
            return;
        sessionGraphSignature = signature;
        const graph = sessionRelationships(sessions);
        const managers = graph.nodes().filter(key => graph.outEdges(key)?.length);
        const focused = managers.includes(scope.value) ? scope.value : '';
        const view = JSON.stringify([filters, focused]);
        scope.replaceChildren();
        addOption(scope, '', 'All Sessions');
        for (const key of managers) {
            const manager = graph.node(key);
            const label = sessionDisplayName(manager);
            addOption(scope, key, label === manager.name ? label : `${label} (${manager.name})`);
        }
        scope.disabled = !managers.length;
        scope.value = focused;
        elements.sessionGraphClear.hidden = !search;
        const team = focused ? dagre.graphlib.alg.preorder(graph, focused) : graph.nodes();
        const visible = new Set();
        let running = 0, waiting = 0, failed = 0;
        for (const key of team) {
            const status = sessionGraphStatus(graph.node(key));
            if (status === 'Active')
                running++;
            else if (status === 'Waiting for input')
                waiting++;
            else if (status === 'Failed' || status === 'Last turn failed')
                failed++;
            else if (current)
                continue;
            let ancestor = key;
            while (ancestor && !visible.has(ancestor)) {
                visible.add(ancestor);
                if (ancestor === focused)
                    break;
                ancestor = graph.predecessors(ancestor)?.[0];
            }
        }
        elements.sessionGraphCount.textContent = `${visible.size} of ${namespaceSessions.length} Sessions · ${running} active · ${waiting} waiting · ${failed} failed`;
        elements.sessionGraphEmpty.hidden = Boolean(visible.size);
        elements.sessionGraphDetails.hidden = !visible.size;
        elements.sessionGraphRates.hidden = !visible.size;
        elements.sessionGraphRefresh.hidden = elements.sessionGraphCoverage.hidden = !sessionFlows || !visible.size;
        elements.sessionGraphFlowKey.hidden = true;
        if (!visible.size) {
            elements.sessionGraphContent.replaceChildren();
            elements.sessionGraphEmpty.textContent = !state.namespace ? 'Select a namespace to view Sessions.' : !namespaceSessions.length
                ? `No Sessions in ${state.namespace}.` : search?.pending ? 'Searching…' : 'No matching Sessions.';
            sessionGraphScope = '';
            return;
        }
        const filtered = graph.filterNodes(key => visible.has(key));
        const { unit, nodes } = sessionGraphRates(filtered.nodes().map(key => graph.node(key)), now);
        elements.sessionGraphRates.textContent = `Node area · ${unit} since creation, including idle time · Dashed circle = unavailable`;
        const root = drawSessionGraph(filtered, nodes);
        const selected = state.selected ? sessionViewKey(state.selected) : '';
        const inspect = [inspectedSession, selected, focused].find(key => visible.has(key)) || filtered.sources()[0];
        const session = graph.node(inspect);
        inspectSessionNode(session, nodes.get(session));
        if (sessionGraphScope !== view || sessionCamera.automatic)
            fitSessionGraph(root);
        sessionGraphScope = view;
    }
    function clearSessionSearch() {
        const search = state.sessionSearch;
        if (!search)
            return;
        state.sessionSearch = null;
        for (const socket of search.sockets)
            socket.close();
        renderSessions();
    }
    async function searchSessionMessages(session, query, search) {
        const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const socket = new WebSocket(`${protocol}//${location.host}/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/connect`);
        search.sockets.add(socket);
        let timeout;
        try {
            return await new Promise((resolve, reject) => {
                timeout = window.setTimeout(reject, 15000);
                socket.onopen = () => socket.send(JSON.stringify({ type: 'search', text: query }));
                socket.onmessage = event => {
                    try {
                        const response = JSON.parse(event.data);
                        if (response.type === 'search')
                            resolve(response.subsessions || []);
                        else
                            reject();
                    }
                    catch (error) {
                        reject(error);
                    }
                };
                socket.onerror = socket.onclose = reject;
            });
        }
        finally {
            window.clearTimeout(timeout);
            search.sockets.delete(socket);
            socket.close();
        }
    }
    async function searchSessions() {
        clearSessionSearch();
        const query = elements.sessionSearchInput.value.trim().toLowerCase();
        if (!query)
            return;
        const search = { sockets: new Set(), matches: new Map(), pending: true, unavailable: 0 };
        state.sessionSearch = search;
        const ready = [];
        for (const session of state.sessions) {
            if ([session.name, sessionDisplayName(session)].some(name => name.toLowerCase().includes(query))) {
                search.matches.set(sessionViewKey(session), [{ id: '', name: 'Main conversation' }]);
            }
            if (session.phase === 'Ready' && !session.resetting)
                ready.push(session);
            else
                search.unavailable++;
        }
        renderSessions();
        const queue = ready.values();
        async function worker() {
            for (const session of queue) {
                if (state.sessionSearch !== search)
                    return;
                try {
                    const matches = await searchSessionMessages(session, query, search);
                    const key = sessionViewKey(session);
                    const nameMatch = search.matches.get(key) || [];
                    search.matches.set(key, [...nameMatch, ...matches.filter(match => match.id || !nameMatch.length)]);
                }
                catch {
                    search.unavailable++;
                }
                if (state.sessionSearch === search)
                    renderSessions();
            }
        }
        await Promise.all(Array.from({ length: Math.min(3, ready.length) }, worker));
        if (state.sessionSearch !== search)
            return;
        search.pending = false;
        renderSessions();
    }
    function renderSessionSearch(search) {
        let count = 0;
        for (const session of state.sessions) {
            for (const match of search.matches.get(sessionViewKey(session)) || []) {
                const button = document.createElement('button');
                button.type = 'button';
                button.className = 'session-search-result';
                button.textContent = sessionDisplayName(session) + (match.id ? ` · ${match.name}` : '');
                button.addEventListener('click', () => selectSession(session, true, { subsessionID: match.id }));
                elements.list.append(button);
                count++;
            }
        }
        const status = document.createElement('div');
        status.className = 'sidebar-empty';
        status.textContent = search.pending ? 'Searching…' : count ? `${count} matching conversation${count === 1 ? '' : 's'}.` : 'No matches found.';
        if (search.unavailable)
            status.textContent += ` Message history unavailable for ${search.unavailable} session${search.unavailable === 1 ? '' : 's'}.`;
        elements.list.append(status);
    }
    function renderSessions() {
        renderSessionAttentionCount();
        if (state.consoleView === 'sessionGraph')
            renderSessionGraph();
        syncSessionArtifacts();
        scheduleCompletionRead();
        if (state.sessionActionKey)
            state.sessionActionTrigger = null;
        elements.list.replaceChildren();
        if (state.sessionSearch) {
            renderSessionSearch(state.sessionSearch);
            syncSessionActionsMenu();
            return;
        }
        if (!state.sessions.length) {
            const empty = document.createElement('div');
            empty.className = 'sidebar-empty';
            empty.textContent = state.namespace ? `No Sessions in ${state.namespace}.` : 'Select a namespace to view Sessions.';
            elements.list.append(empty);
            syncSessionActionsMenu();
            return;
        }
        const sections = orderedSessionSections();
        if (!sections.length) {
            for (const session of state.sessions)
                elements.list.append(createSessionListItem(session));
            syncSessionActionsMenu();
            return;
        }
        const sessionsBySection = new Map();
        for (const session of state.sessions) {
            const section = session.section || '';
            if (!sessionsBySection.has(section))
                sessionsBySection.set(section, []);
            sessionsBySection.get(section).push(session);
        }
        for (const [sectionIndex, section] of sections.entries()) {
            const sectionSessions = sessionsBySection.get(section) || [];
            const group = document.createElement('section');
            group.className = 'session-section-group';
            const heading = document.createElement('h2');
            heading.className = 'session-section-heading';
            const title = document.createElement('span');
            title.className = 'session-section-title';
            title.draggable = true;
            title.title = 'Drag to reorder section';
            const dragHandle = document.createElement('span');
            dragHandle.className = 'session-section-drag-handle';
            dragHandle.setAttribute('aria-hidden', 'true');
            dragHandle.textContent = '⠿';
            const name = document.createElement('span');
            name.textContent = section || 'Unsectioned';
            title.append(dragHandle, name);
            const tools = document.createElement('span');
            tools.className = 'session-section-tools';
            const count = document.createElement('span');
            count.className = 'session-section-count';
            count.textContent = String(sectionSessions.length);
            tools.append(count);
            for (const [direction, symbol, action] of [[-1, '↑', 'up'], [1, '↓', 'down']]) {
                const button = document.createElement('button');
                button.className = 'session-section-order-button';
                button.type = 'button';
                button.textContent = symbol;
                button.title = `Move ${name.textContent} section ${action}`;
                button.setAttribute('aria-label', button.title);
                button.dataset.section = section;
                button.dataset.direction = String(direction);
                button.disabled = direction < 0 ? sectionIndex === 0 : sectionIndex === sections.length - 1;
                button.addEventListener('click', () => moveSectionByOffset(section, direction));
                tools.append(button);
            }
            heading.append(title, tools);
            group.append(heading);
            for (const session of sectionSessions) {
                group.append(createSessionListItem(session, true));
            }
            configureSectionDrag(group, heading, title, section);
            elements.list.append(group);
        }
        syncSessionActionsMenu();
    }
    function createSessionListItem(session, draggable = false) {
        const item = document.createElement('div');
        const key = sessionKey(session);
        const assigningSection = state.sectionAssignments.has(key);
        item.className = `session-item has-conversations${assigningSection ? ' section-saving' : ''}`;
        const attentionLabel = sessionAttentionLabel(session);
        if (attentionLabel)
            item.classList.add('needs-attention');
        const button = document.createElement('button');
        button.className = 'session-item-select';
        button.type = 'button';
        button.draggable = draggable && !assigningSection;
        const dot = document.createElement('span');
        const displayStatus = sessionDisplayStatus(session);
        dot.className = `phase-dot ${String(displayStatus).toLowerCase().replaceAll(' ', '-')}`;
        const text = document.createElement('span');
        const titleRow = document.createElement('div');
        titleRow.className = 'session-item-title-row';
        const name = document.createElement('div');
        name.className = 'session-item-name';
        name.textContent = sessionDisplayName(session);
        titleRow.append(name);
        const timestamp = createSessionTimestamp(session, true, 'session-item-time');
        const recency = document.createElement('span');
        recency.className = 'session-item-recency';
        if (session.alertsMuted) {
            const muted = document.createElement('span');
            muted.className = 'session-notifications-muted';
            muted.title = 'Notifications muted for everyone';
            muted.setAttribute('role', 'img');
            muted.setAttribute('aria-label', muted.title);
            const bell = graphSVG('svg', { viewBox: '0 0 24 24', 'aria-hidden': 'true' });
            bell.append(graphSVG('path', { d: 'M3 3l18 18M6.5 6.5A6 6 0 0 0 6 9c0 5-2 6-2 8h13M9 3.8A6 6 0 0 1 18 9c0 2 .3 3.5 1 5M10 20a2.5 2.5 0 0 0 4 0' }));
            muted.append(bell);
            recency.append(muted);
        }
        if (timestamp)
            recency.append(timestamp);
        if (attentionLabel) {
            const attentionDot = document.createElement('span');
            attentionDot.className = 'session-attention-dot';
            attentionDot.setAttribute('aria-hidden', 'true');
            recency.append(attentionDot);
        }
        titleRow.append(recency);
        const meta = document.createElement('div');
        meta.className = 'session-item-meta';
        const provider = document.createElement('span');
        provider.className = 'provider-badge';
        provider.textContent = providerLabel(session.provider);
        const namespace = document.createElement('span');
        namespace.className = 'session-item-namespace';
        namespace.textContent = sessionDisplayName(session) === session.name ? `· ${session.namespace}` : `· ${session.namespace}/${session.name}`;
        const activity = document.createElement('span');
        activity.className = 'session-item-activity';
        activity.textContent = `· ${displayStatus}`;
        meta.append(provider);
        if (session.model) {
            const model = document.createElement('span');
            model.className = 'session-model';
            model.textContent = `· ${session.model}`;
            model.title = session.model;
            meta.append(model);
        }
        meta.append(namespace, activity);
        text.append(titleRow, meta);
        if (attentionLabel) {
            const label = document.createElement('div');
            label.className = 'session-attention-label';
            label.textContent = attentionLabel;
            text.append(label);
        }
        if (session.branch) {
            const branch = document.createElement('div');
            branch.className = 'session-item-branch';
            branch.textContent = session.branch;
            branch.title = session.branch;
            text.append(branch);
        }
        button.append(dot, text);
        button.addEventListener('click', () => selectSession(session, true, { subsessionID: '' }));
        item.append(button);
        const actions = document.createElement('button');
        actions.className = 'session-item-actions';
        actions.type = 'button';
        actions.textContent = '…';
        actions.title = `Actions for ${sessionDisplayName(session)}`;
        actions.setAttribute('aria-label', actions.title);
        actions.setAttribute('aria-haspopup', 'menu');
        actions.setAttribute('aria-controls', 'session-actions-menu');
        actions.setAttribute('aria-expanded', 'false');
        actions.dataset.sessionKey = sessionViewKey(session);
        actions.draggable = false;
        actions.addEventListener('click', event => {
            event.stopPropagation();
            toggleSessionActionsMenu(session, actions);
        });
        item.append(actions);
        if (state.sessionActionKey === actions.dataset.sessionKey)
            state.sessionActionTrigger = actions;
        const link = createPullRequestLink(session.pullRequest, 'session-item-pull-request');
        if (link) {
            item.classList.add('has-pull-request');
            link.draggable = false;
            item.append(link);
        }
        if (button.draggable)
            configureSessionDrag(item, button, session);
        appendSessionConversations(item, session, button);
        return item;
    }
    function sessionActionsTarget() {
        return state.sessions.find(session => sessionViewKey(session) === state.sessionActionKey) || null;
    }
    function sessionActionButtons() {
        return Array.from(elements.list.querySelectorAll('.session-item-actions'));
    }
    function restoreSessionActionFocus(session, fallbackIndex) {
        const buttons = sessionActionButtons();
        const target = buttons.find(button => button.dataset.sessionKey === sessionViewKey(session));
        const fallback = buttons[Math.min(Math.max(fallbackIndex, 0), buttons.length - 1)];
        (target || fallback || elements.newSessionButton).focus();
    }
    async function runSessionMenuAction(event, action) {
        const session = sessionActionsTarget();
        if (!session)
            return;
        const restoreFocus = event.detail === 0;
        const generation = state.namespaceGeneration;
        const fallbackIndex = sessionActionButtons().indexOf(state.sessionActionTrigger);
        closeSessionActionsMenu();
        await action(session);
        if (restoreFocus && generation === state.namespaceGeneration)
            restoreSessionActionFocus(session, fallbackIndex);
    }
    async function toggleSessionNotifications(session) {
        const key = sessionViewKey(session);
        if (!session.uid || state.notificationUpdates.has(key))
            return;
        const generation = state.namespaceGeneration;
        state.notificationUpdates.add(key);
        try {
            const updated = await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/notifications`, { method: 'PATCH', body: JSON.stringify({ uid: session.uid, alertsMuted: !session.alertsMuted }) });
            if (generation !== state.namespaceGeneration)
                return;
            const current = state.sessions.find(item => sessionViewKey(item) === key);
            if (!current)
                return;
            state.sessionListGeneration++;
            current.alertsMuted = updated.alertsMuted;
            if (state.selected && sessionViewKey(state.selected) === key)
                state.selected.alertsMuted = updated.alertsMuted;
            renderSessions();
            showToast(updated.alertsMuted ? 'Session notifications muted for everyone' : 'Session notifications unmuted for everyone');
        }
        catch (error) {
            if (generation !== state.namespaceGeneration)
                return;
            showToast(errorMessage(error));
            const status = error.status;
            if (status === 404 || status === 409)
                await loadSessions({ quiet: true });
        }
        finally {
            state.notificationUpdates.delete(key);
            syncSessionActionsMenu();
        }
    }
    function artifactEndpoint(session) {
        if (!session?.uid || session.namespace !== state.artifactNamespace || session.namespace !== state.namespace)
            return '';
        const key = [session.namespace, session.name].map(encodeURIComponent).join('/');
        return `/api/sessions/${key}/artifacts/${encodeURIComponent(session.uid)}`;
    }
    let artifactHeader = null;
    let artifactDialog = null;
    const artifactWrites = new Map();
    function readArtifacts(endpoint, signal) {
        const read = () => api(endpoint, { method: 'GET', signal });
        // Authorized changes continue after the dialog closes. Reopening must read their outcome.
        const pending = artifactWrites.get(endpoint);
        return pending ? pending.then(read, read) : read();
    }
    function syncSessionArtifacts() {
        if (artifactDialog && !artifactDialog.current())
            artifactDialog.close();
        const session = state.consoleView === 'sessions' ? state.selected : null;
        const endpoint = artifactEndpoint(session);
        elements.sessionArtifacts.hidden = !endpoint;
        const visible = endpoint && !document.hidden;
        const notification = session?.lastNotification?.id;
        if (visible && artifactDialog?.endpoint === endpoint)
            return;
        if (visible && artifactHeader?.endpoint === endpoint && artifactHeader.notification === notification)
            return;
        artifactHeader?.controller.abort();
        elements.artifactCount.textContent = '';
        artifactHeader = null;
        if (!visible)
            return;
        const controller = new AbortController();
        artifactHeader = { endpoint, notification, controller };
        void readArtifacts(endpoint, controller.signal).then(result => {
            if (!controller.signal.aborted)
                elements.artifactCount.textContent = String(result.artifacts.length || '');
        }).catch(() => {
            // Keep background failures quiet. Opening the dialog retries and explains any failure.
        });
    }
    function openArtifactDialog(session) {
        const endpoint = artifactEndpoint(session);
        if (!endpoint)
            return;
        artifactDialog?.close();
        const dialog = requiredElement('#artifact-dialog');
        const reload = requiredElement('#artifact-refresh');
        const list = requiredElement('#artifact-list');
        const message = requiredElement('#artifact-message');
        const controller = new AbortController();
        let busy = false;
        const view = state.consoleView;
        const selected = state.selected && sessionViewKey(state.selected);
        const key = sessionViewKey(session);
        const current = () => state.consoleView === view && selected === (state.selected && sessionViewKey(state.selected))
            && (view !== 'sessionGraph' || inspectedSession === key)
            && state.sessions.some(item => sessionViewKey(item) === key && artifactEndpoint(item) === endpoint);
        function clear() {
            list.replaceChildren();
            requiredElement('#artifact-instructions').hidden = true;
            requiredElement('#artifact-description').textContent = '';
            requiredElement('#artifact-limit').textContent = '';
            message.textContent = '';
        }
        function close() {
            controller.abort();
            artifactDialog = null;
            clear();
            reload.onclick = null;
            if (dialog.open)
                dialog.close();
        }
        artifactDialog = { endpoint, current, close };
        dialog.onclose = () => {
            if (dialog.open || controller.signal.aborted)
                return;
            close();
            if (busy && artifactHeader?.endpoint === endpoint)
                artifactHeader = null;
            syncSessionArtifacts();
            if (view === 'sessionGraph' && current()) {
                elements.sessionGraphDetails.querySelector('#session-graph-artifacts')?.focus({ preventScroll: true });
            }
        };
        reload.onclick = () => refresh('GET');
        requiredElement('#artifact-session').textContent = `${session.namespace} / ${session.name}`;
        function row({ name, id, revision, shareID }, canManage) {
            const item = document.createElement('li');
            const details = document.createElement('div');
            const title = document.createElement('strong');
            title.textContent = name;
            const path = document.createElement('span');
            path.textContent = `/artifacts/${encodeURIComponent(id)}/`;
            details.append(title, path);
            const link = document.createElement('a');
            link.href = path.textContent;
            link.target = '_blank';
            link.rel = 'noopener noreferrer';
            link.textContent = 'Open';
            link.setAttribute('aria-label', `Open ${name}`);
            function copyButton(kind, url) {
                const copy = document.createElement('button');
                copy.type = 'button';
                copy.className = 'secondary-button';
                copy.textContent = `Copy ${kind} link`;
                copy.setAttribute('aria-label', `Copy ${kind} link for ${name}`);
                copy.onclick = async () => {
                    try {
                        await writeClipboardText(url, dialog);
                        if (list.contains(copy))
                            message.textContent = `Copied ${kind} link for ${name}`;
                    }
                    catch (error) {
                        if (list.contains(copy))
                            message.textContent = errorMessage(error);
                    }
                };
                return copy;
            }
            item.append(details, link, copyButton('private', link.href));
            if (canManage) {
                const page = `${endpoint}/${encodeURIComponent(id)}`;
                const share = document.createElement('button');
                share.type = 'button';
                share.className = 'secondary-button';
                share.textContent = shareID ? 'Stop sharing' : 'Share…';
                share.setAttribute('aria-label', shareID ? `Stop sharing ${name}` : `Share ${name}`);
                share.onclick = () => {
                    if (shareID) {
                        return refresh('DELETE', `${page}/share`, revision);
                    }
                    if (window.confirm(`Share “${name}”? Anyone with the link can view this version without signing in. Changing the content or removing the page will invalidate the shared link.`)) {
                        return refresh('PUT', `${page}/share`, revision);
                    }
                };
                if (revision && !shareID)
                    item.append(share);
                const remove = document.createElement('button');
                remove.type = 'button';
                remove.className = 'artifact-remove';
                remove.textContent = 'Remove';
                remove.setAttribute('aria-label', `Remove ${name}`);
                remove.onclick = () => {
                    if (window.confirm(`Remove “${name}” and permanently invalidate all its links? Other pages will stay available.`)) {
                        return refresh('DELETE', page);
                    }
                };
                item.append(remove);
                if (shareID) {
                    const shared = document.createElement('div');
                    shared.className = 'artifact-sharing';
                    const access = document.createElement('strong');
                    access.textContent = 'Anyone with the link';
                    const url = new URL(`/shared-artifacts/${encodeURIComponent(shareID)}/`, window.location.origin);
                    shared.append(access, copyButton('shared', url.href), share);
                    item.append(shared);
                }
            }
            return item;
        }
        async function refresh(method, url = endpoint, version) {
            if (busy || controller.signal.aborted)
                return;
            busy = true;
            reload.setAttribute('aria-disabled', 'true');
            if (artifactHeader?.endpoint === endpoint) {
                artifactHeader.controller.abort();
                elements.artifactCount.textContent = '';
            }
            clear();
            message.textContent = 'Loading…';
            try {
                const request = method === 'GET' ? readArtifacts(endpoint, controller.signal)
                    : api(url, { method, headers: version ? { 'If-Match': `"${version}"` } : {} });
                if (method !== 'GET')
                    artifactWrites.set(endpoint, request);
                const result = await request;
                if (controller.signal.aborted)
                    return;
                if (artifactHeader?.endpoint === endpoint)
                    elements.artifactCount.textContent = String(result.artifacts.length || '');
                message.textContent = '';
                requiredElement('#artifact-description').textContent = !result.artifacts.length
                    ? 'No pages yet. Refresh after publishing.'
                    : result.canManage ? 'Private links require chat access. Shared links work without sign-in and expire when the page content changes.'
                        : 'View only. Private links require chat access to this Session.';
                requiredElement('#artifact-limit').textContent = result.canManage
                    ? `${result.artifacts.length} of ${result.limit} pages · 1 MiB per page`
                    : `${result.artifacts.length} published ${result.artifacts.length === 1 ? 'page' : 'pages'}`;
                list.replaceChildren(...result.artifacts.map(page => row(page, result.canManage)));
                requiredElement('#artifact-instructions').hidden = !result.canManage;
            }
            catch (error) {
                if (controller.signal.aborted)
                    return;
                if (artifactHeader?.endpoint === endpoint)
                    artifactHeader = null;
                message.textContent = errorMessage(error);
            }
            finally {
                if (method !== 'GET')
                    artifactWrites.delete(endpoint);
                busy = false;
                if (!controller.signal.aborted)
                    reload.removeAttribute('aria-disabled');
            }
        }
        void refresh('GET');
        dialog.showModal();
    }
    function positionSessionActionsMenu(trigger) {
        const triggerBounds = trigger.getBoundingClientRect();
        const menuBounds = elements.sessionActionsMenu.getBoundingClientRect();
        const margin = 8;
        const gap = 4;
        const left = Math.max(margin, Math.min(triggerBounds.right - menuBounds.width, window.innerWidth - menuBounds.width - margin));
        let top = triggerBounds.bottom + gap;
        if (top + menuBounds.height > window.innerHeight - margin) {
            top = Math.max(margin, triggerBounds.top - menuBounds.height - gap);
        }
        elements.sessionActionsMenu.style.left = `${left}px`;
        elements.sessionActionsMenu.style.top = `${top}px`;
    }
    function closeSessionActionsMenu(restoreFocus = false) {
        const trigger = state.sessionActionTrigger;
        if (trigger)
            trigger.setAttribute('aria-expanded', 'false');
        elements.sessionActionsMenu.hidden = true;
        elements.sessionActionsMenu.removeAttribute('aria-label');
        state.sessionActionKey = '';
        state.sessionActionTrigger = null;
        if (restoreFocus && trigger)
            trigger.focus();
    }
    function sessionLifecycleAction(session) {
        return session?.userSuspended || session?.idleSuspended ? 'resume' : 'suspend';
    }
    function updateSessionActionsMenu(session) {
        elements.sessionNotificationsLabel.textContent = session.alertsMuted ? 'Unmute notifications' : 'Mute notifications';
        elements.sessionActionNotifications.disabled = !session.uid || state.notificationUpdates.has(sessionViewKey(session));
        const action = sessionLifecycleAction(session);
        elements.sessionActionLifecycle.textContent = action === 'resume' ? 'Resume' : 'Suspend';
        elements.sessionActionArtifact.hidden = !artifactEndpoint(session);
        elements.sessionActionReset.disabled = Boolean(session.resetting);
        elements.sessionActionsMenu.setAttribute('aria-label', `Actions for ${sessionDisplayName(session)}`);
    }
    function openSessionActionsMenu(session, trigger) {
        closeSessionActionsMenu();
        state.sessionActionKey = sessionViewKey(session);
        state.sessionActionTrigger = trigger;
        trigger.setAttribute('aria-expanded', 'true');
        updateSessionActionsMenu(session);
        elements.sessionActionsMenu.hidden = false;
        positionSessionActionsMenu(trigger);
        elements.sessionActionRename.focus();
    }
    function toggleSessionActionsMenu(session, trigger) {
        if (!elements.sessionActionsMenu.hidden && state.sessionActionKey === sessionViewKey(session)) {
            closeSessionActionsMenu(true);
            return;
        }
        openSessionActionsMenu(session, trigger);
    }
    function syncSessionActionsMenu() {
        if (!state.sessionActionKey)
            return;
        const session = sessionActionsTarget();
        if (!session || !state.sessionActionTrigger) {
            closeSessionActionsMenu();
            return;
        }
        state.sessionActionTrigger.setAttribute('aria-expanded', 'true');
        updateSessionActionsMenu(session);
        positionSessionActionsMenu(state.sessionActionTrigger);
    }
    function handleSessionActionsFocusOut(event) {
        const relatedTarget = event.relatedTarget;
        if (elements.sessionActionsMenu.contains(relatedTarget) || state.sessionActionTrigger?.contains(relatedTarget))
            return;
        if (event.relatedTarget) {
            closeSessionActionsMenu();
            return;
        }
        const trigger = state.sessionActionTrigger;
        window.setTimeout(() => {
            if (trigger !== state.sessionActionTrigger)
                return;
            if (elements.sessionActionsMenu.contains(document.activeElement) || trigger?.contains(document.activeElement))
                return;
            closeSessionActionsMenu();
        }, 0);
    }
    function sectionLabel(section) {
        return section || 'Unsectioned';
    }
    function sectionOrderStorageKey(namespace) {
        return `${sectionOrderStoragePrefix}${namespace}`;
    }
    function uniqueSectionOrder(value) {
        if (!Array.isArray(value))
            return [];
        const seen = new Set();
        return value.filter((section) => {
            if (typeof section !== 'string' || seen.has(section))
                return false;
            seen.add(section);
            return true;
        });
    }
    function savedSectionOrder(namespace = state.namespace) {
        const cached = state.sectionOrders.get(namespace);
        if (cached)
            return cached;
        let order = [];
        try {
            order = uniqueSectionOrder(JSON.parse(window.localStorage.getItem(sectionOrderStorageKey(namespace)) || '[]'));
        }
        catch (_) {
            order = [];
        }
        state.sectionOrders.set(namespace, order);
        return order;
    }
    function storeSectionOrder(order, namespace = state.namespace) {
        const normalized = uniqueSectionOrder(order);
        state.sectionOrders.set(namespace, normalized);
        try {
            window.localStorage.setItem(sectionOrderStorageKey(namespace), JSON.stringify(normalized));
            return true;
        }
        catch (_) {
            return false;
        }
    }
    function orderedSessionSections() {
        const available = Array.from(new Set(state.sessions.map(session => session.section || '')));
        if (!available.some(Boolean))
            return [];
        if (!available.includes(''))
            available.push('');
        const availableSet = new Set(available);
        const ordered = savedSectionOrder().filter(section => availableSet.delete(section));
        const remaining = Array.from(availableSet).sort((left, right) => {
            if (!left)
                return 1;
            if (!right)
                return -1;
            return left.localeCompare(right, undefined, { sensitivity: 'base' });
        });
        return ordered.concat(remaining);
    }
    function reorderSections(sections, section, target, after) {
        if (section === target || !sections.includes(section) || !sections.includes(target))
            return sections;
        const reordered = sections.filter(item => item !== section);
        let targetIndex = reordered.indexOf(target);
        if (after)
            targetIndex += 1;
        reordered.splice(targetIndex, 0, section);
        return reordered;
    }
    function focusSectionOrderControl(section, direction) {
        const controls = Array.from(elements.list.querySelectorAll('.session-section-order-button'))
            .filter(button => button.dataset.section === section);
        const preferred = controls.find(button => Number(button.dataset.direction) === direction);
        const target = preferred && !preferred.disabled ? preferred : controls.find(button => !button.disabled);
        if (target)
            target.focus();
    }
    function applySectionOrder(order, section, focusDirection = 0) {
        const persisted = storeSectionOrder(order);
        renderSessions();
        if (focusDirection)
            focusSectionOrderControl(section, focusDirection);
        showToast(persisted
            ? `Moved ${sectionLabel(section)} section`
            : `Moved ${sectionLabel(section)} section, but browser storage is unavailable`);
    }
    function moveSectionByOffset(section, offset) {
        const sections = orderedSessionSections();
        const index = sections.indexOf(section);
        const targetIndex = index + offset;
        if (index < 0 || targetIndex < 0 || targetIndex >= sections.length)
            return;
        const reordered = [...sections];
        [reordered[index], reordered[targetIndex]] = [reordered[targetIndex], reordered[index]];
        applySectionOrder(reordered, section, offset);
    }
    function clearSidebarDropIndicators() {
        for (const group of elements.list.querySelectorAll('.session-section-group')) {
            group.classList.remove('session-drop-target', 'section-drop-before', 'section-drop-after');
        }
    }
    function finishSidebarDrag() {
        state.sidebarDrag = null;
        clearSidebarDropIndicators();
    }
    function configureSessionDrag(item, handle, session) {
        handle.addEventListener('dragstart', event => {
            state.sidebarDrag = { kind: 'session', session };
            item.classList.add('dragging');
            event.dataTransfer.effectAllowed = 'move';
            event.dataTransfer.setData('text/plain', sessionKey(session));
        });
        handle.addEventListener('dragend', () => {
            item.classList.remove('dragging');
            finishSidebarDrag();
        });
    }
    function configureSectionDrag(group, heading, title, section) {
        title.addEventListener('dragstart', event => {
            state.sidebarDrag = { kind: 'section', section };
            group.classList.add('dragging');
            event.dataTransfer.effectAllowed = 'move';
            event.dataTransfer.setData('text/plain', sectionLabel(section));
        });
        title.addEventListener('dragend', () => {
            group.classList.remove('dragging');
            finishSidebarDrag();
        });
        group.addEventListener('dragover', event => {
            const drag = state.sidebarDrag;
            if (!drag)
                return;
            if (drag.kind === 'session') {
                if ((drag.session.section || '') === section)
                    return;
                event.preventDefault();
                clearSidebarDropIndicators();
                group.classList.add('session-drop-target');
            }
            else {
                if (drag.section === section)
                    return;
                event.preventDefault();
                clearSidebarDropIndicators();
                const bounds = heading.getBoundingClientRect();
                group.classList.add(event.clientY >= bounds.top + bounds.height / 2 ? 'section-drop-after' : 'section-drop-before');
            }
            event.dataTransfer.dropEffect = 'move';
        });
        group.addEventListener('drop', event => {
            const drag = state.sidebarDrag;
            if (!drag)
                return;
            if (drag.kind === 'session') {
                if ((drag.session.section || '') === section)
                    return;
                event.preventDefault();
                finishSidebarDrag();
                void moveSessionToSection(drag.session, section);
                return;
            }
            if (drag.section === section)
                return;
            event.preventDefault();
            const bounds = heading.getBoundingClientRect();
            const reordered = reorderSections(orderedSessionSections(), drag.section, section, event.clientY >= bounds.top + bounds.height / 2);
            finishSidebarDrag();
            applySectionOrder(reordered, drag.section);
        });
    }
    function sessionSectionNames() {
        return Array.from(new Set(state.sessions.map(session => session.section).filter((section) => Boolean(section))))
            .sort((left, right) => left.localeCompare(right, undefined, { sensitivity: 'base' }));
    }
    function createsNewSection(select) {
        return select.selectedOptions[0]?.dataset.createSection === 'true';
    }
    function populateSectionSelect(select, selected, emptyLabel, createNew = false) {
        const sections = sessionSectionNames();
        select.replaceChildren();
        const actions = document.createElement('optgroup');
        actions.label = 'Actions';
        addOption(actions, '', emptyLabel);
        const createOption = addOption(actions, '', '＋ Create new section…');
        createOption.dataset.createSection = 'true';
        select.append(actions);
        if (sections.length) {
            const existing = document.createElement('optgroup');
            existing.label = 'Existing sections';
            for (const section of sections)
                addOption(existing, section, section);
            select.append(existing);
        }
        select.selectedIndex = 0;
        if (createNew)
            createOption.selected = true;
        else if (sections.includes(selected))
            select.value = selected;
    }
    function updateCustomSectionField(select, input) {
        const custom = createsNewSection(select);
        input.hidden = !custom;
        input.required = custom;
        if (!custom)
            input.value = '';
        validateCustomSectionField(select, input);
    }
    function validateCustomSectionField(select, input) {
        const empty = createsNewSection(select) && !input.value.trim();
        input.setCustomValidity(empty ? 'Enter a section name' : '');
    }
    function selectedSection(select, input) {
        return createsNewSection(select) ? input.value.trim() : select.value;
    }
    function selectedSectionPayload(select, input, includeEmpty = false) {
        const section = selectedSection(select, input);
        return section || includeEmpty ? { section } : {};
    }
    async function saveSessionSectionAssignment(session, section) {
        const generation = state.namespaceGeneration;
        const updated = await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/section`, { method: 'PATCH', body: JSON.stringify({ section }) });
        if (generation !== state.namespaceGeneration)
            return updated;
        state.sessions = state.sessions.map(item => sessionKey(item) === sessionKey(updated) ? updated : item);
        if (state.selected && sessionKey(state.selected) === sessionKey(updated))
            state.selected = updated;
        renderSectionOptions();
        renderSessions();
        renderHeader();
        return updated;
    }
    async function saveSessionDisplayName(session, displayName) {
        const generation = state.namespaceGeneration;
        const updated = await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/display-name`, { method: 'PATCH', body: JSON.stringify({ displayName }) });
        if (generation !== state.namespaceGeneration)
            return updated;
        state.sessions = state.sessions.map(item => sessionKey(item) === sessionKey(updated) ? updated : item);
        if (state.selected && sessionKey(state.selected) === sessionKey(updated))
            state.selected = updated;
        renderSessions();
        renderHeader();
        return updated;
    }
    async function moveSessionToSection(session, section) {
        const key = sessionKey(session);
        if ((session.section || '') === section || state.sectionAssignments.has(key))
            return;
        const generation = state.namespaceGeneration;
        state.sectionAssignments.add(key);
        renderSessions();
        try {
            await saveSessionSectionAssignment(session, section);
            if (generation === state.namespaceGeneration) {
                showToast(section ? `Moved Session to ${section}` : 'Moved Session to Unsectioned');
            }
        }
        catch (error) {
            if (generation === state.namespaceGeneration)
                showToast(errorMessage(error));
        }
        finally {
            state.sectionAssignments.delete(key);
            if (generation === state.namespaceGeneration)
                renderSessions();
        }
    }
    function renderSectionOptions() {
        const selected = elements.sectionSelect.value;
        const createNew = createsNewSection(elements.sectionSelect);
        populateSectionSelect(elements.sectionSelect, selected, 'No section (leave unsectioned)', createNew);
        updateCustomSectionField(elements.sectionSelect, elements.sectionCustom);
    }
    function resetSectionSelection() {
        elements.sectionSelect.selectedIndex = 0;
        elements.sectionCustom.value = '';
    }
    async function loadSessions({ quiet = false, throwOnError = false, updateLocation = true } = {}) {
        if (!state.namespace)
            return;
        const namespace = state.namespace;
        const generation = state.namespaceGeneration;
        const listGeneration = ++state.sessionListGeneration;
        try {
            const sessions = await api(`/api/sessions?namespace=${encodeURIComponent(namespace)}`);
            if (generation !== state.namespaceGeneration || listGeneration !== state.sessionListGeneration)
                return;
            state.sessions = sessions;
            syncCompletionReads(sessions);
            pruneBrowserNotifications(sessions);
            notifySessions(sessions);
            void syncPushSubscription().catch(error => {
                const message = `Could not enable background notifications: ${errorMessage(error)}`;
                if (state.browserAlertsMessage !== message)
                    showToast(message);
                state.browserAlertsMessage = message;
                renderBrowserAlerts();
            });
            renderSectionOptions();
            if (state.selected) {
                const selected = state.selected;
                const current = sessions.find(item => sessionKey(item) === sessionKey(selected));
                if (current) {
                    if (state.selected.uid && current.uid && state.selected.uid !== current.uid) {
                        discardSessionView(state.selected);
                        selectSession(current, false, { updateLocation: false });
                        if (updateLocation)
                            updateConsoleLocation(true);
                    }
                    else {
                        const beganReset = !state.selected.resetting && current.resetting;
                        const becameReady = (state.selected.phase !== 'Ready' || state.selected.resetting) && current.phase === 'Ready' && !current.resetting;
                        const becameNotReady = state.selected.phase === 'Ready' && current.phase !== 'Ready';
                        state.selected = current;
                        if (beganReset || becameNotReady)
                            closeSocket();
                        if (beganReset) {
                            resetCurrentSessionView();
                        }
                        renderHeader();
                        if (becameReady)
                            connectSocket();
                    }
                }
                else {
                    discardSessionView(state.selected);
                    selectSession(null, false, { updateLocation: false });
                    if (updateLocation)
                        updateConsoleLocation(true);
                }
            }
            renderSessions();
            return sessions;
        }
        catch (error) {
            if (generation !== state.namespaceGeneration || listGeneration !== state.sessionListGeneration)
                return;
            if (throwOnError)
                throw error;
            if (!quiet)
                showToast(errorMessage(error));
        }
    }
    async function loadIdentity() {
        const config = await api('/api/config');
        state.artifactNamespace = config.artifactNamespace || '';
        state.webPushPublicKey = config.webPushPublicKey || '';
        state.webPushConfigurationLoaded = true;
        const identity = requiredElement('#console-identity');
        identity.hidden = !config.username;
        identity.textContent = config.username ? `Signed in as ${config.username}` : '';
        return config;
    }
    async function loadNamespaceOptions(preferred = state.namespace, { onlyPreferred = false } = {}) {
        const generation = state.namespaceGeneration;
        elements.activeNamespace.setAttribute('aria-busy', 'true');
        elements.newSessionButton.disabled = !state.namespace;
        elements.welcomeNew.disabled = !state.namespace;
        try {
            const query = onlyPreferred ? `?namespace=${encodeURIComponent(preferred)}` : '';
            const result = await api(`/api/namespaces${query}`);
            if (generation !== state.namespaceGeneration)
                return null;
            if (onlyPreferred && !result.namespaces.length)
                return '';
            state.namespaces = result.namespaces;
            const namespaces = state.namespaces.length ? state.namespaces : [''];
            const options = elements.activeNamespace.options;
            if (options.length !== namespaces.length || namespaces.some((namespace, index) => options[index].value !== namespace || options[index].textContent !== (namespace || 'No accessible namespaces'))) {
                elements.activeNamespace.replaceChildren();
                for (const namespace of namespaces)
                    addOption(elements.activeNamespace, namespace, namespace || 'No accessible namespaces');
            }
            const selected = state.namespaces.includes(preferred) ? preferred
                : state.namespaces.includes(state.defaultNamespace) ? state.defaultNamespace : state.namespaces[0] || '';
            if (elements.activeNamespace.value !== selected)
                elements.activeNamespace.value = selected;
            elements.newSessionButton.disabled = !selected;
            elements.welcomeNew.disabled = !selected;
            elements.namespaceStatus.hidden = Boolean(selected);
            elements.namespaceStatus.textContent = selected ? '' : 'No namespace access. Ask an administrator to add you as a member, then reopen this list.';
            return selected;
        }
        catch (error) {
            if (generation !== state.namespaceGeneration)
                return null;
            elements.namespaceStatus.hidden = false;
            elements.namespaceStatus.textContent = `Unable to load namespaces: ${errorMessage(error)}`;
            throw error;
        }
        finally {
            elements.activeNamespace.setAttribute('aria-busy', 'false');
        }
    }
    async function loadConfig() {
        const config = await loadIdentity();
        state.defaultNamespace = config.defaultNamespace;
        let discoverNamespaces = false;
        try {
            const preferred = sessionLocation(window.location.pathname)?.namespace || resourceLocation(window.location.pathname)?.namespace || new URLSearchParams(window.location.search).get('namespace') || window.localStorage.getItem('kelos-console-namespace') || state.defaultNamespace;
            let namespace = await loadNamespaceOptions(preferred, { onlyPreferred: true });
            discoverNamespaces = Boolean(namespace);
            if (namespace === '')
                namespace = await loadNamespaceOptions(preferred);
            if (namespace !== null)
                state.namespace = namespace;
        }
        catch {
            state.namespace = '';
            elements.activeNamespace.replaceChildren();
            addOption(elements.activeNamespace, '', 'Open to load namespaces');
        }
        elements.activeNamespace.disabled = false;
        elements.namespace.value = state.namespace;
        for (const label of elements.namespaceLabels)
            label.textContent = state.namespace || 'No namespace selected';
        if (state.namespace)
            window.localStorage.setItem('kelos-console-namespace', state.namespace);
        else {
            window.localStorage.removeItem('kelos-console-namespace');
            renderOverview();
            renderResources();
            renderSessions();
        }
        return discoverNamespaces;
    }
    function refreshNamespaces() {
        if (!state.namespaceRefresh) {
            state.namespaceRefresh = loadNamespaceOptions().then(async (namespace) => {
                if (namespace !== null)
                    await switchNamespace(namespace);
            }).finally(() => { state.namespaceRefresh = null; });
        }
        return state.namespaceRefresh;
    }
    function defaultSessionYAML() {
        return `apiVersion: kelos.dev/v1alpha2
kind: Session
metadata:
  name: my-session
  namespace: ${state.namespace}
spec:
  worker:
    type: claude-code
    credentials:
      type: api-key
      secretRef:
        name: claude-credentials
`;
    }
    function setCreationMode(mode) {
        const yaml = mode === 'yaml';
        const spawner = mode === 'spawner';
        state.creationMode = spawner ? 'spawner' : yaml ? 'yaml' : 'form';
        elements.formFields.hidden = yaml || spawner;
        elements.formFields.disabled = yaml || spawner;
        elements.sessionSourcePicker.hidden = spawner;
        elements.spawnerFields.hidden = !spawner;
        elements.yamlPanel.hidden = !yaml;
        elements.yaml.disabled = !yaml;
        elements.yaml.required = yaml;
        elements.formMode.setAttribute('aria-selected', String(!yaml && !spawner));
        elements.yamlMode.setAttribute('aria-selected', String(yaml));
        elements.spawnerMode.setAttribute('aria-selected', String(spawner));
        elements.createButton.textContent = yaml ? 'Apply YAML' : 'Create session';
        if (yaml && !elements.yaml.value.trim())
            elements.yaml.value = defaultSessionYAML();
        updateCreationBusyState();
    }
    function renderSessionSpawnerOptions() {
        const selected = elements.sessionSpawner.value;
        elements.sessionSpawner.replaceChildren();
        addOption(elements.sessionSpawner, '', state.sessionSpawners.length ? 'Choose a SessionSpawner…' : 'No SessionSpawners available');
        for (const name of state.sessionSpawners)
            addOption(elements.sessionSpawner, name, name);
        if (state.sessionSpawners.includes(selected))
            elements.sessionSpawner.value = selected;
    }
    async function loadSessionSpawnerOptions() {
        const namespace = state.namespace;
        const generation = ++state.sourceGeneration;
        setSourceLoading(true);
        elements.dialogError.textContent = '';
        try {
            const names = await api(`/api/sessionspawners?namespace=${encodeURIComponent(namespace)}`);
            if (generation !== state.sourceGeneration || namespace !== state.namespace)
                return;
            state.sessionSpawners = names;
            renderSessionSpawnerOptions();
        }
        catch (error) {
            if (generation !== state.sourceGeneration || namespace !== state.namespace)
                return;
            state.sessionSpawners = [];
            renderSessionSpawnerOptions();
            elements.dialogError.textContent = errorMessage(error);
        }
        finally {
            if (generation === state.sourceGeneration)
                setSourceLoading(false);
        }
    }
    function updateVolumeClaimFields() {
        const enabled = elements.persistentVolume.checked;
        elements.volumeClaimFields.hidden = !enabled;
        elements.form.elements.storageRequest.required = enabled;
        elements.form.elements.accessMode.required = enabled;
    }
    async function loadOptions() {
        if (!state.namespace)
            return;
        const namespace = state.namespace;
        const generation = state.namespaceGeneration;
        let options;
        try {
            options = await api(`/api/options?namespace=${encodeURIComponent(namespace)}`);
        }
        catch (error) {
            if (generation !== state.namespaceGeneration)
                return;
            throw error;
        }
        if (generation !== state.namespaceGeneration)
            return;
        state.options = options;
        renderSessionSourceOptions();
        renderCredentialOptions();
        renderWorkspaceOptions();
        renderAgentConfigOptions();
    }
    function resetNamespaceReferences() {
        state.sessionSpawners = [];
        renderSessionSpawnerOptions();
        state.selectedAgentConfigs = [];
        state.sourceGeneration += 1;
        setSourceLoading(false);
        state.sourceStorageClassNamePresent = false;
        state.loadedSource = null;
        elements.sessionSource.value = '';
        elements.sessionSourceStatus.hidden = true;
        elements.sessionSourceStatus.textContent = '';
        elements.credentialSecret.value = '';
        elements.credentialSecretCustom.value = '';
        elements.workspace.value = '';
        elements.workspaceCustom.value = '';
        resetSectionSelection();
    }
    async function switchNamespace(namespace, { updateLocation = true } = {}) {
        namespace = namespace.trim();
        if (namespace === state.namespace)
            return;
        if (namespace && !state.namespaces.includes(namespace))
            throw new Error('Choose an accessible namespace.');
        const hadLoadedSource = Boolean(state.loadedSource);
        if (state.resourceDetail)
            closeResourceDetail(false, { updateLocation: false });
        state.namespace = namespace;
        if (state.consoleView === 'sessionGraph') {
            clearSessionFlows();
            // History navigation loads counts in setConsoleView once the destination is known.
            if (updateLocation)
                void refreshSessionFlows();
        }
        if (state.consoleView === 'resource')
            setConsoleView('resources', { updateLocation: false });
        clearSessionSearch();
        elements.sessionSearchInput.value = '';
        state.namespaceGeneration += 1;
        state.adminGeneration += 1;
        state.memberGeneration += 1;
        state.memberInventory = null;
        state.memberEditing = null;
        elements.memberDialog.close();
        elements.memberList.replaceChildren();
        elements.memberGroups.replaceChildren();
        elements.memberError.hidden = true;
        state.adminEditorGeneration += 1;
        state.adminEditing = null;
        elements.adminEditor.close();
        elements.adminCollections.replaceChildren();
        if (state.consoleView === 'admin')
            void loadAdmin();
        state.sessions = [];
        state.resourceGroups = [];
        state.resourceRelationships = [];
        state.options = { credentials: [], workspaces: [], agentConfigs: [], sessions: [] };
        if (namespace)
            window.localStorage.setItem('kelos-console-namespace', namespace);
        else
            window.localStorage.removeItem('kelos-console-namespace');
        elements.activeNamespace.value = namespace;
        elements.namespace.value = namespace;
        for (const label of elements.namespaceLabels)
            label.textContent = namespace || 'No namespace selected';
        resetNamespaceReferences();
        elements.yaml.value = '';
        if (hadLoadedSource)
            resetSourceValues();
        renderSessionSourceOptions();
        renderSectionOptions();
        renderCredentialOptions();
        renderWorkspaceOptions();
        renderAgentConfigOptions();
        renderOverview();
        renderResourceKindOptions();
        renderResources();
        selectSession(null, false, { updateLocation });
        if (updateLocation)
            updateConsoleLocation();
        await Promise.all([loadSessions({ updateLocation }), loadOptions(), loadResources()]);
    }
    function addOption(select, value, label) {
        const option = document.createElement('option');
        option.value = value;
        option.textContent = label;
        select.append(option);
        return option;
    }
    function credentialTypeLabel(type) {
        return type === 'api-key' ? 'API key' : type === 'oauth' ? 'OAuth' : type;
    }
    function renderSessionSourceOptions() {
        const previous = elements.sessionSource.value;
        elements.sessionSource.replaceChildren();
        addOption(elements.sessionSource, '', 'Start from scratch');
        for (const name of state.options.sessions)
            addOption(elements.sessionSource, name, name);
        if (state.options.sessions.includes(previous))
            elements.sessionSource.value = previous;
    }
    function renderCredentialOptions() {
        const selected = elements.credentialSecret.selectedOptions[0];
        const previous = {
            value: elements.credentialSecret.value,
            name: selected?.dataset.name,
            type: selected?.dataset.type,
        };
        elements.credentialSecret.replaceChildren();
        addOption(elements.credentialSecret, '', 'Choose a credential…');
        const credentials = state.options.credentials.filter(option => option.provider === elements.provider.value);
        credentials.forEach((credential, index) => {
            const option = addOption(elements.credentialSecret, `credential-${index}`, `${credential.name} · ${credentialTypeLabel(credential.type)}`);
            option.dataset.name = credential.name;
            option.dataset.type = credential.type;
        });
        addOption(elements.credentialSecret, customOption, 'Enter another Secret name…');
        if (previous.value === customOption) {
            elements.credentialSecret.value = customOption;
        }
        else if (previous.name) {
            const match = Array.from(elements.credentialSecret.options).find(option => option.dataset.name === previous.name && option.dataset.type === previous.type);
            if (match)
                elements.credentialSecret.value = match.value;
        }
        else if (!credentials.length) {
            elements.credentialSecret.value = customOption;
        }
        updateCredentialField();
    }
    function updateCredentialField() {
        const none = elements.credentialType.value === 'none';
        elements.secretField.hidden = none;
        elements.credentialSecret.required = !none;
        const custom = !none && elements.credentialSecret.value === customOption;
        elements.credentialSecretCustom.hidden = !custom;
        elements.credentialSecretCustom.required = custom;
    }
    function selectedCredentialName() {
        const option = elements.credentialSecret.selectedOptions[0];
        if (option?.dataset.name)
            return option.dataset.name;
        if (elements.credentialSecret.value === customOption)
            return elements.credentialSecretCustom.value.trim();
        return '';
    }
    function renderWorkspaceOptions() {
        const previous = elements.workspace.value;
        elements.workspace.replaceChildren();
        addOption(elements.workspace, '', 'No workspace');
        for (const name of state.options.workspaces)
            addOption(elements.workspace, name, name);
        addOption(elements.workspace, customOption, 'Enter another Workspace name…');
        if (Array.from(elements.workspace.options).some(option => option.value === previous)) {
            elements.workspace.value = previous;
        }
        updateWorkspaceField();
    }
    function updateWorkspaceField() {
        const custom = elements.workspace.value === customOption;
        elements.workspaceCustom.hidden = !custom;
        elements.workspaceCustom.required = custom;
    }
    function selectedWorkspaceName() {
        if (elements.workspace.value === customOption)
            return elements.workspaceCustom.value.trim();
        return elements.workspace.value;
    }
    function renderAgentConfigOptions() {
        const previous = elements.agentConfig.value;
        elements.agentConfig.replaceChildren();
        const available = state.options.agentConfigs.filter(name => !state.selectedAgentConfigs.includes(name));
        const placeholder = !state.options.agentConfigs.length
            ? 'No AgentConfigs available'
            : available.length ? 'Add an AgentConfig…' : 'All AgentConfigs selected';
        addOption(elements.agentConfig, '', placeholder);
        for (const name of available)
            addOption(elements.agentConfig, name, name);
        if (Array.from(elements.agentConfig.options).some(option => option.value === previous)) {
            elements.agentConfig.value = previous;
        }
        elements.agentConfig.disabled = !available.length;
        elements.addAgentConfig.disabled = !elements.agentConfig.value;
        renderSelectedAgentConfigs();
    }
    function renderSelectedAgentConfigs() {
        elements.selectedAgentConfigs.replaceChildren();
        if (!state.selectedAgentConfigs.length) {
            const empty = document.createElement('span');
            empty.className = 'selected-options-empty';
            empty.textContent = 'None selected';
            elements.selectedAgentConfigs.append(empty);
            return;
        }
        state.selectedAgentConfigs.forEach((name, index) => {
            const chip = document.createElement('span');
            chip.className = 'selected-option';
            const order = document.createElement('span');
            order.className = 'selected-option-order';
            order.textContent = String(index + 1);
            const label = document.createElement('span');
            label.textContent = name;
            const remove = document.createElement('button');
            remove.type = 'button';
            remove.setAttribute('aria-label', `Remove AgentConfig ${name}`);
            remove.textContent = '×';
            remove.addEventListener('click', () => {
                state.selectedAgentConfigs.splice(index, 1);
                renderAgentConfigOptions();
            });
            chip.append(order, label, remove);
            elements.selectedAgentConfigs.append(chip);
        });
    }
    function setSourceCredential(credentials) {
        const type = credentials?.type || 'none';
        elements.credentialType.value = type;
        renderCredentialOptions();
        const name = credentials?.secretRef?.name || '';
        const match = Array.from(elements.credentialSecret.options).find(option => option.dataset.name === name && option.dataset.type === type);
        if (match) {
            elements.credentialSecret.value = match.value;
            elements.credentialSecretCustom.value = '';
        }
        else if (name) {
            elements.credentialSecret.value = customOption;
            elements.credentialSecretCustom.value = name;
        }
        updateCredentialField();
    }
    function setSourceWorkspace(workspaceRef) {
        const name = workspaceRef?.name || '';
        renderWorkspaceOptions();
        if (!name || state.options.workspaces.includes(name)) {
            elements.workspace.value = name;
            elements.workspaceCustom.value = '';
        }
        else {
            elements.workspace.value = customOption;
            elements.workspaceCustom.value = name;
        }
        updateWorkspaceField();
    }
    function sourceFitsForm(manifest) {
        const allowedSpecFields = new Set(['worker', 'suspend', 'initialBranch', 'initialPrompt', 'volumeClaimTemplate']);
        if (Object.keys(manifest.spec).some(key => !allowedSpecFields.has(key)))
            return false;
        if (manifest.spec.suspend === true)
            return false;
        const worker = manifest.spec.worker;
        const allowedWorkerFields = new Set(['type', 'credentials', 'model', 'workspaceRef', 'agentConfigRefs']);
        if (Object.keys(worker).some(key => !allowedWorkerFields.has(key)))
            return false;
        const claim = manifest.spec.volumeClaimTemplate;
        if (!claim)
            return true;
        const allowedClaimFields = new Set(['accessModes', 'resources', 'storageClassName']);
        if (Object.keys(claim).some(key => !allowedClaimFields.has(key)))
            return false;
        if (!Array.isArray(claim.accessModes) || claim.accessModes.length !== 1)
            return false;
        const resources = claim.resources || {};
        if (Object.keys(resources).some(key => key !== 'requests'))
            return false;
        const requests = resources.requests || {};
        return Object.keys(requests).length === 1 && typeof requests.storage === 'string';
    }
    function describeSourceReferences(manifest) {
        const worker = manifest.spec.worker;
        const references = [];
        if (worker.credentials?.secretRef?.name)
            references.push(`Secret ${worker.credentials.secretRef.name}`);
        if (worker.workspaceRef?.name)
            references.push(`Workspace ${worker.workspaceRef.name}`);
        if (worker.agentConfigRefs?.length) {
            references.push(`AgentConfigs ${worker.agentConfigRefs.map(reference => reference.name).join(', ')}`);
        }
        let description = references.length
            ? ` Namespace references: ${references.join('; ')}.`
            : ' No direct credential, Workspace, or AgentConfig references.';
        const advanced = [];
        if (worker.podOverrides)
            advanced.push('Pod overrides');
        if (manifest.spec.volumeClaimTemplate)
            advanced.push('persistent-volume settings');
        if (advanced.length) {
            description += ` Review ${advanced.join(' and ')} in YAML for additional namespace-scoped references.`;
        }
        return description;
    }
    function populateSessionSource(detail) {
        const manifest = detail.manifest;
        const worker = manifest.spec.worker;
        elements.form.elements.name.value = '';
        elements.namespace.value = detail.namespace;
        elements.provider.value = worker.type;
        elements.form.elements.model.value = worker.model || '';
        elements.form.elements.initialBranch.value = manifest.spec.initialBranch || '';
        elements.form.elements.initialPrompt.value = manifest.spec.initialPrompt || '';
        setSourceCredential(worker.credentials);
        setSourceWorkspace(worker.workspaceRef);
        state.selectedAgentConfigs = (worker.agentConfigRefs || []).map(reference => reference.name);
        renderAgentConfigOptions();
        const claim = manifest.spec.volumeClaimTemplate;
        state.sourceStorageClassNamePresent = Boolean(claim && 'storageClassName' in claim);
        elements.persistentVolume.checked = Boolean(claim);
        elements.form.elements.storageRequest.value = claim?.resources?.requests?.storage || '10Gi';
        elements.form.elements.accessMode.value = claim?.accessModes?.[0] || 'ReadWriteOnce';
        elements.form.elements.storageClassName.value = claim?.storageClassName ?? '';
        updateVolumeClaimFields();
        elements.yaml.value = detail.yaml;
        const formCompatible = sourceFitsForm(manifest);
        elements.sessionSourceStatus.textContent =
            `Loaded reusable settings from Session ${detail.namespace}/${detail.name}. Enter a name for the new Session.` +
                describeSourceReferences(manifest) +
                (formCompatible ? '' : ' YAML mode is required to preserve settings that the form cannot represent.');
        elements.sessionSourceStatus.hidden = false;
        state.loadedSource = { name: detail.name, namespace: detail.namespace, formCompatible };
        elements.formMode.disabled = !formCompatible;
        if (!formCompatible)
            setCreationMode('yaml');
    }
    function resetSourceValues() {
        const mode = state.creationMode;
        elements.form.reset();
        state.selectedAgentConfigs = [];
        state.sourceStorageClassNamePresent = false;
        state.loadedSource = null;
        elements.formMode.disabled = false;
        elements.namespace.value = state.namespace;
        elements.yaml.value = '';
        elements.sessionSourceStatus.hidden = true;
        elements.sessionSourceStatus.textContent = '';
        renderSessionSourceOptions();
        renderSectionOptions();
        renderCredentialOptions();
        renderWorkspaceOptions();
        renderAgentConfigOptions();
        updateVolumeClaimFields();
        setCreationMode(mode);
    }
    function updateCreationBusyState() {
        const busy = state.sourceLoading || state.creatingSession;
        elements.sessionSource.disabled = busy || state.creationMode === 'spawner';
        elements.formMode.disabled = busy || state.loadedSource?.formCompatible === false;
        elements.yamlMode.disabled = busy;
        elements.spawnerMode.disabled = busy;
        elements.spawnerFields.disabled = busy || state.creationMode !== 'spawner';
        elements.createButton.disabled = busy;
    }
    function setSourceLoading(loading) {
        state.sourceLoading = loading;
        updateCreationBusyState();
    }
    function setCreatingSession(creating) {
        state.creatingSession = creating;
        updateCreationBusyState();
    }
    async function loadSessionSource(name) {
        const generation = ++state.sourceGeneration;
        if (!name) {
            setSourceLoading(false);
            resetSourceValues();
            return;
        }
        const namespace = state.namespace;
        setSourceLoading(true);
        elements.dialogError.textContent = '';
        try {
            const detail = await api(`/api/sessions/${encodeURIComponent(namespace)}/${encodeURIComponent(name)}`);
            if (generation !== state.sourceGeneration || namespace !== state.namespace)
                return;
            populateSessionSource(detail);
        }
        catch (error) {
            if (generation === state.sourceGeneration) {
                elements.sessionSource.value = state.loadedSource?.name || '';
                elements.dialogError.textContent = errorMessage(error);
            }
        }
        finally {
            if (generation === state.sourceGeneration)
                setSourceLoading(false);
        }
    }
    function selectSession(session, resumeIdle = false, { updateLocation = true, subsessionID } = {}) {
        savePromptDraft(state.selected);
        state.subsessionRequestID = '';
        state.subsessionRequestText = '';
        elements.subsessionDialog.close();
        closeSessionSectionEditor();
        closeSocket();
        saveCurrentSessionView();
        state.messagesScrollTop = 0;
        state.messagesScrollPaused = false;
        state.selected = session;
        if (updateLocation && state.consoleView === 'sessions')
            updateConsoleLocation();
        state.subsessionNotificationID = subsessionID === undefined ? session?.lastNotification?.id || '' : '';
        if (session && subsessionID !== undefined) {
            state.subsessionSelections.set(sessionViewKey(session), subsessionID);
        }
        state.currentView = null;
        setActiveView('conversation');
        restorePromptDraft(session);
        renderPendingAttachments();
        elements.messages.replaceChildren();
        elements.pending.replaceChildren();
        elements.changesList.replaceChildren();
        renderSessions();
        renderHeader();
        elements.sidebar.classList.remove('open');
        if (elements.openSidebar)
            elements.openSidebar.setAttribute('aria-expanded', 'false');
        if (!session) {
            resetCurrentSessionView();
            state.replayingHistory = false;
            state.pinHistoryToBottom = false;
            elements.messages.append(elements.welcome || createWelcome());
            return;
        }
        if (resumeIdle && session.idleSuspended)
            resumeIdleSession(session);
        const view = cachedSessionView(session);
        const hasCachedMessages = view.messages.hasChildNodes();
        const hasCachedHistory = hasCachedMessages && !view.statusPlaceholder;
        activateSessionView(view);
        state.pinHistoryToBottom = true;
        if (view.historyLoaded) {
            connectSocket();
            scheduleBottomAnchor();
            return;
        }
        if (hasCachedHistory) {
            if (session.phase === 'Ready')
                connectSocket();
            scheduleBottomAnchor();
            return;
        }
        elements.messages.replaceChildren();
        const loading = document.createElement('div');
        loading.className = 'welcome';
        const title = document.createElement('h1');
        title.textContent = session.resetting ? 'Resetting the Session…' : session.phase === 'Ready' ? 'Opening conversation…' : 'Preparing the Session Pod…';
        const detail = document.createElement('p');
        detail.textContent = session.message || 'The controller is preparing the workspace and agent runtime.';
        loading.append(title, detail);
        elements.messages.append(loading);
        view.statusPlaceholder = true;
        if (session.phase === 'Ready' && !session.resetting)
            connectSocket();
        scheduleBottomAnchor();
    }
    async function resumeIdleSession(session) {
        try {
            await requestSessionLifecycleAction(session, 'resume');
        }
        catch (error) {
            showToast(errorMessage(error));
        }
    }
    async function requestSessionLifecycleAction(session, action) {
        const generation = state.namespaceGeneration;
        const updated = await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/${action}`, { method: 'POST' });
        if (generation !== state.namespaceGeneration)
            return updated;
        state.sessionListGeneration += 1;
        state.sessions = state.sessions.map(item => sessionKey(item) === sessionKey(updated) ? updated : item);
        if (state.selected && sessionKey(state.selected) === sessionKey(updated))
            state.selected = updated;
        renderSessions();
        renderHeader();
        return updated;
    }
    async function suspendSession(session) {
        if (!session || session.userSuspended || state.suspendingSession)
            return;
        const generation = state.namespaceGeneration;
        const key = sessionKey(session);
        const selected = state.selected && sessionKey(state.selected) === key;
        state.suspendingSession = true;
        renderHeader();
        if (selected) {
            closeSocket();
            setConnection('connecting', 'Suspending');
        }
        try {
            await requestSessionLifecycleAction(session, 'suspend');
            if (generation === state.namespaceGeneration)
                showToast('Session suspend requested');
        }
        catch (error) {
            if (generation === state.namespaceGeneration) {
                showToast(errorMessage(error));
                if (selected && state.selected && sessionKey(state.selected) === key)
                    connectSocket();
            }
        }
        finally {
            state.suspendingSession = false;
            renderHeader();
        }
    }
    async function resumeSession(session) {
        if (!session || sessionLifecycleAction(session) !== 'resume' || state.resumingSession)
            return;
        const generation = state.namespaceGeneration;
        state.resumingSession = true;
        renderHeader();
        try {
            await requestSessionLifecycleAction(session, 'resume');
            if (generation === state.namespaceGeneration)
                showToast('Session resume requested');
        }
        catch (error) {
            if (generation === state.namespaceGeneration)
                showToast(errorMessage(error));
        }
        finally {
            state.resumingSession = false;
            renderHeader();
        }
    }
    function toggleSessionSuspension(session) {
        return sessionLifecycleAction(session) === 'resume' ? resumeSession(session) : suspendSession(session);
    }
    function suspendSelectedSession() {
        return suspendSession(state.selected);
    }
    function resumeSelectedSession() {
        return resumeSession(state.selected);
    }
    function createWelcome() {
        const welcome = document.createElement('div');
        welcome.className = 'welcome';
        const title = document.createElement('h1');
        title.textContent = 'Choose a Session';
        const text = document.createElement('p');
        text.textContent = 'Select a conversation from the sidebar or create a new one.';
        welcome.append(title, text);
        return welcome;
    }
    function renderHeader() {
        renderSubsessionForm();
        const session = state.selected;
        const child = Boolean(selectedSubsession());
        refreshSessionProgress();
        elements.terminalTab.disabled = !sessionTerminal.available(session);
        elements.viewChoice.disabled = !session;
        elements.terminalChoice.disabled = elements.terminalTab.disabled;
        sessionTerminal.sync(session);
        if (elements.terminalTab.disabled && !elements.terminalView.hidden)
            setActiveView('conversation');
        elements.displayNameButton.hidden = !session || Boolean(selectedSubsession());
        elements.displayNameButton.disabled = !session;
        renderSelectedSessionSection(session);
        if (child)
            elements.sectionForm.hidden = true;
        elements.suspendButton.hidden = !session || Boolean(session.userSuspended) || child;
        elements.suspendButton.disabled = !session || Boolean(session.userSuspended) || state.suspendingSession;
        elements.resumeButton.hidden = !Boolean(session?.userSuspended) || child;
        elements.resumeButton.disabled = !Boolean(session?.userSuspended) || state.resumingSession;
        elements.resetButton.hidden = child;
        elements.deleteButton.hidden = child;
        elements.resetButton.disabled = !session || Boolean(session.resetting);
        elements.deleteButton.disabled = !session;
        elements.conversationTab.disabled = !session;
        elements.changesTab.disabled = !session;
        updateComposerAction();
        if (!session) {
            renderConversationHeading();
            elements.title.textContent = 'Choose a session';
            elements.meta.textContent = 'Select an existing conversation or create one.';
            setConnection('idle', 'Not connected');
            setComposer(false);
            renderRuntimeStatus();
            return;
        }
        renderConversationHeading();
        const resourceName = sessionDisplayName(session) === session.name ? session.namespace : `${session.namespace}/${session.name}`;
        const details = child ? [providerLabel(session.provider)] : [resourceName, providerLabel(session.provider)];
        if (session.model)
            details.push(session.model);
        if (session.credentialName)
            details.push(`Credential: ${session.credentialName}`);
        if (!child)
            details.push(sessionDisplayStatus(session));
        if (session.branch)
            details.push(session.branch);
        const detailText = document.createElement('span');
        detailText.className = 'session-meta-details';
        detailText.textContent = details.join(' · ');
        elements.meta.replaceChildren(detailText);
        const link = createPullRequestLink(session.pullRequest, 'session-meta-pull-request');
        if (link) {
            const separator = document.createElement('span');
            separator.className = 'session-meta-separator';
            separator.textContent = '·';
            elements.meta.append(separator, link);
        }
        const timestamp = child ? null : createSessionTimestamp(session, false, 'session-meta-time');
        if (timestamp) {
            const separator = document.createElement('span');
            separator.className = 'session-meta-separator';
            separator.textContent = '·';
            elements.meta.append(separator, timestamp);
        }
        if (session.resetting) {
            setConnection('connecting', 'Resetting');
            setComposer(false);
        }
        else if (session.phase !== 'Ready') {
            setConnection(session.phase === 'Failed' ? 'error' : 'connecting', session.phase || 'Pending');
            setComposer(!session.phase || session.phase === 'Pending');
        }
        renderRuntimeStatus();
    }
    function setConnection(status, label) {
        elements.connection.dataset.state = status;
        elements.connection.lastChild.textContent = label;
    }
    function setComposer(enabled) {
        renderSubsessionForm();
        elements.input.disabled = !enabled;
        elements.attachFiles.disabled = !enabled || state.sendingMessage;
        if (!enabled)
            state.promptSuggestion = '';
        updateComposerAction();
    }
    function usesTouchComposer() {
        return window.matchMedia('(pointer: coarse)').matches;
    }
    function composerInterruptAction() {
        return state.activeTurn && (elements.input.disabled || (!elements.input.value.trim() && currentAttachmentFiles().length === 0));
    }
    function supportsSessionCommand(command) {
        if (Array.isArray(state.runtimeStatus?.commands))
            return state.runtimeStatus.commands.includes(command);
        const provider = state.selected?.provider;
        return command === 'goal' ? !provider || provider === 'codex' || provider === 'claude-code'
            : command === 'loop' ? !provider || provider === 'claude-code' : true;
    }
    function composerCommand() {
        const text = elements.input.value.trim().replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '');
        let kind = 'message';
        let prefix = '';
        let action = 'Send';
        let detail = '';
        let invalid = false;
        if (text.startsWith('!')) {
            kind = 'shell';
            prefix = text.match(/^!\p{White_Space}*[^\p{White_Space}]*/u)[0];
            action = state.activeTurn ? 'Queue command' : 'Run command';
            invalid = !text.slice(1).match(/[^\p{White_Space}]/u);
            detail = invalid ? 'Enter a command after !' : 'Runs directly in the Session workspace';
        }
        else if (/^\/loop(?:\p{White_Space}|$)/u.test(text)) {
            kind = 'loop';
            prefix = '/loop';
            action = 'Start loop';
            detail = state.activeTurn ? 'Queued until active work ends; use /interrupt to apply sooner' : "Uses Claude Code's native loop scheduling";
            if (state.selected?.provider === 'codex') {
                action = 'Run loop';
                detail = 'Uses the enabled Codex loop skill';
            }
            else if (state.selected?.provider === 'opencode') {
                action = 'Run loop';
                detail = "Uses OpenCode's registered loop command";
            }
            if (state.activeTurn)
                detail = 'Queued until active work ends; use /interrupt to apply sooner';
            if (!supportsSessionCommand('loop')) {
                invalid = true;
                detail = '/loop is not available in this Session';
            }
        }
        else if (/^\/goal(?:\p{White_Space}|$)/u.test(text)) {
            kind = 'goal';
            prefix = '/goal';
            const args = text.match(/[^\p{White_Space}]+/gu).slice(1);
            action = args.length === 0 ? 'Show goal' : 'Start goal';
            if (args[0] === 'edit') {
                action = 'Edit goal';
                invalid = args.length === 1;
            }
            else if (args.length === 1 && ['pause', 'resume', 'clear'].includes(args[0])) {
                action = `${args[0][0].toUpperCase()}${args[0].slice(1)} goal`;
            }
            if (args.length > 0 && action !== 'Start goal') {
                prefix = text.match(/^\/goal\p{White_Space}+[^\p{White_Space}]+/u)[0];
            }
            const descriptions = {
                'Show goal': 'View the current objective and status',
                'Start goal': 'Start an objective with automatic continuation',
                'Edit goal': 'Update the current objective',
                'Pause goal': 'Finish the current turn, then pause automatic continuation',
                'Resume goal': 'Resume automatic continuation',
                'Clear goal': 'Remove the current goal',
            };
            detail = invalid ? 'Enter an objective after /goal edit' : descriptions[action];
            if (state.selected?.provider === 'claude-code') {
                invalid = false;
                action = args.length === 0 ? 'Show goal' : args.length === 1 && ['clear', 'stop', 'off', 'reset', 'none', 'cancel'].includes(args[0].toLowerCase()) ? 'Clear goal' : 'Start goal';
                prefix = action === 'Clear goal' ? text : '/goal';
                detail = action === 'Start goal' ? "Sets or replaces Claude Code's completion condition" : descriptions[action];
                if (state.activeTurn)
                    detail = 'Queued until active work ends; use /interrupt to apply sooner';
            }
            else if (state.selected?.provider === 'opencode') {
                action = 'Run goal';
                prefix = '/goal';
                invalid = false;
                detail = "Uses OpenCode's registered goal command";
                if (state.activeTurn)
                    detail = 'Queued until active work ends; use /interrupt to apply sooner';
            }
            if (!supportsSessionCommand('goal')) {
                invalid = true;
                detail = '/goal is not available in this Session';
            }
        }
        if (kind !== 'message' && currentAttachmentFiles().length > 0) {
            invalid = true;
            detail = 'Remove attachments to use a command';
        }
        if (state.pendingMessage && (kind === 'shell' || kind === 'loop' || kind === 'goal' && (!state.activeTurn || ['claude-code', 'opencode'].includes(state.selected?.provider || '')))) {
            invalid = true;
            detail = 'Wait for pending work to start or remove it before submitting a command';
        }
        return { kind, prefix, action, detail, invalid };
    }
    function syncComposerHighlight() {
        if (elements.composerWrap.hidden || elements.sessionsView.hidden)
            return;
        elements.composerHighlight.style.width = `${elements.input.clientWidth}px`;
        elements.composerHighlight.scrollTop = elements.input.scrollTop;
        elements.composerHighlight.scrollLeft = elements.input.scrollLeft;
    }
    function renderComposerCommand(command, interrupt) {
        const kind = elements.input.disabled || interrupt ? 'message' : command.kind;
        const changed = elements.composer.dataset.command !== kind;
        elements.composer.dataset.command = kind;
        elements.composer.dataset.invalid = String(command.invalid);
        elements.input.setAttribute('aria-label', kind === 'shell' ? 'Shell command' : kind === 'goal' ? 'Goal command' : 'Message');
        elements.composerCommandHelp.hidden = kind === 'message';
        if (elements.composerCommandHelp.textContent !== command.detail)
            elements.composerCommandHelp.textContent = command.detail;
        elements.composerHighlight.hidden = kind === 'message';
        if (kind === 'message') {
            elements.composerHighlight.replaceChildren();
        }
        else {
            const text = elements.input.value;
            const leading = text.slice(0, text.indexOf(command.prefix));
            const prefix = document.createElement('mark');
            prefix.textContent = command.prefix;
            elements.composerHighlight.replaceChildren(document.createTextNode(leading), prefix, document.createTextNode(text.slice(leading.length + command.prefix.length) + '\u200b'));
        }
        if (changed)
            resizeComposer();
        syncComposerHighlight();
    }
    function acceptPromptSuggestion() {
        if (elements.useSuggestion.hidden)
            return;
        elements.input.value = state.promptSuggestion;
        elements.input.focus();
        savePromptDraft(state.selected);
        resizeComposer();
        updateComposerAction();
    }
    function updateComposerAction() {
        const connected = state.socket && state.socket.readyState === WebSocket.OPEN;
        elements.promptsButton.disabled = !connected;
        const suggestion = !elements.input.disabled && !elements.input.value && !state.activeTurn && !state.pendingMessage
            && !state.sendingMessage && !currentAttachmentFiles().length ? state.promptSuggestion : '';
        elements.useSuggestion.hidden = !suggestion;
        const placeholder = elements.input.disabled ? 'Choose a ready session to start chatting'
            : suggestion || (state.selected?.provider === 'codex' ? 'Ask Codex to do anything' : 'Message the agent…');
        if (elements.input.placeholder !== placeholder) {
            elements.input.placeholder = placeholder;
            resizeComposer();
        }
        const interrupt = composerInterruptAction();
        const command = composerCommand();
        renderComposerCommand(command, interrupt);
        let action = 'send';
        if (interrupt)
            action = 'interrupt';
        else if (command.kind !== 'message')
            action = command.action.toLowerCase();
        else if (/^\/now(?:\s|$)/u.test(elements.input.value.trimStart()))
            action = 'send now';
        else if (state.activeTurn)
            action = 'send follow-up';
        else if (state.pendingMessage)
            action = 'add to pending';
        const actionSymbol = interrupt ? '■' : '↑';
        const buttonLabel = interrupt ? 'Interrupt active work' : command.kind === 'message' ? 'Send message' : command.action;
        elements.send.dataset.action = interrupt ? 'interrupt' : command.kind === 'message' ? 'send' : 'command';
        elements.send.textContent = !interrupt && command.kind !== 'message' ? command.action : actionSymbol;
        elements.send.setAttribute('aria-label', buttonLabel);
        elements.send.title = buttonLabel;
        elements.send.disabled = !connected || state.sendingMessage || (interrupt ? state.interrupting : elements.input.disabled || command.invalid);
        elements.composerHint.textContent = !interrupt && command.invalid ? command.detail : usesTouchComposer()
            ? (!interrupt && command.kind !== 'message'
                ? `Tap ${command.action} · Return for a new line`
                : `Tap ${actionSymbol} to ${action} · Return for a new line · !COMMAND · /goal · /loop`)
            : (interrupt && elements.input.disabled
                ? `Click ${actionSymbol} to interrupt`
                : action === 'send follow-up'
                    ? 'Enter to send follow-up · Ctrl+Enter to send now · Shift+Enter for a new line'
                    : `Enter to ${action} · Shift+Enter for a new line · !COMMAND · /goal · /loop`);
    }
    function closeSocket() {
        state.connectionDeferred = false;
        state.jumpToLatestPending = false;
        state.changesRequestID = '';
        state.changesRefreshPending = false;
        closePromptHistory();
        state.socketGeneration += 1;
        if (state.reconnectTimer !== null)
            window.clearTimeout(state.reconnectTimer);
        state.reconnectTimer = null;
        if (state.bottomScrollFrame !== null) {
            window.cancelAnimationFrame(state.bottomScrollFrame);
            state.bottomScrollFrame = null;
        }
        if (state.socket) {
            state.socket.onclose = null;
            state.socket.close();
            state.socket = null;
        }
        cancelOlderHistoryPage();
        setComposer(false);
        updateComposerAction();
    }
    function connectSocket() {
        if (!state.selected || state.selected.phase !== 'Ready' || state.selected.resetting)
            return;
        if (state.consoleView === 'sessionGraph') {
            state.connectionDeferred = true;
            return;
        }
        const pinToBottom = state.pinHistoryToBottom || messagesNearBottom();
        closeSocket();
        state.replayingHistory = true;
        state.pinHistoryToBottom = pinToBottom;
        const generation = state.socketGeneration;
        const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
        const namespace = encodeURIComponent(state.selected.namespace);
        const name = encodeURIComponent(state.selected.name);
        const socket = new WebSocket(`${protocol}//${location.host}/api/sessions/${namespace}/${name}/connect`);
        state.socket = socket;
        setConnection('connecting', 'Connecting');
        socket.addEventListener('open', () => {
            if (generation !== state.socketGeneration)
                return;
            state.reconnectDelay = 800;
            const historyLoaded = Boolean(state.currentView?.historyLoaded);
            socket.send(JSON.stringify({
                type: 'subscribe',
                subsessionId: selectedSubsession(),
                since: historyLoaded ? state.lastEventID : 0,
                journalId: historyLoaded ? state.currentView?.journalID || '' : '',
                historyBounds: true,
                historyItems: sessionHistoryItemLimit,
                historyBytes: sessionHistoryByteLimit,
            }));
            submitSubsession();
            setConnection('connected', 'Connected');
            setComposer(true);
            updateComposerAction();
            renderHistoryControl();
            if (!elements.messages.hidden && !elements.messages.contains(document.activeElement))
                elements.input.focus();
        });
        socket.addEventListener('message', event => {
            if (generation !== state.socketGeneration)
                return;
            try {
                handleEvent(JSON.parse(event.data));
            }
            catch (error) {
                showToast(`Could not read Session event: ${errorMessage(error)}`);
            }
        });
        socket.addEventListener('close', () => {
            if (generation !== state.socketGeneration || !state.selected)
                return;
            state.socket = null;
            closePromptHistory();
            cancelOlderHistoryPage();
            setConnection('error', 'Reconnecting');
            setComposer(false);
            updateComposerAction();
            state.reconnectTimer = window.setTimeout(connectSocket, state.reconnectDelay);
            state.reconnectDelay = Math.min(state.reconnectDelay * 1.8, 10000);
        });
        socket.addEventListener('error', () => {
            void loadIdentity().catch(() => { });
            socket.close();
        });
    }
    function ensureConversation() {
        if (!elements.messages.querySelector('.welcome'))
            return;
        elements.messages.replaceChildren();
        if (state.currentView)
            state.currentView.statusPlaceholder = false;
    }
    function trimURLSuffix(value) {
        const openingBrackets = '([{';
        const closingBrackets = ')]}';
        const bracketBalance = [0, 0, 0];
        for (const character of value) {
            const openingIndex = openingBrackets.indexOf(character);
            if (openingIndex >= 0)
                bracketBalance[openingIndex]++;
            const closingIndex = closingBrackets.indexOf(character);
            if (closingIndex >= 0)
                bracketBalance[closingIndex]--;
        }
        let end = value.length;
        while (end > 0) {
            const character = value[end - 1];
            if ('.,;:!?'.includes(character)) {
                end--;
                continue;
            }
            const closingIndex = closingBrackets.indexOf(character);
            if (closingIndex < 0 || bracketBalance[closingIndex] >= 0)
                break;
            bracketBalance[closingIndex]++;
            end--;
        }
        return value.slice(0, end);
    }
    function appendLink(parent, href, label, depth, scanBudget) {
        let url;
        try {
            url = new URL(href);
        }
        catch {
            return false;
        }
        if (url.protocol !== 'http:' && url.protocol !== 'https:')
            return false;
        const link = document.createElement('a');
        link.href = url.href;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        appendInlineMarkdown(link, label, '', depth + 1, false, scanBudget);
        parent.append(link);
        return true;
    }
    async function writeClipboardText(text, container = document.body) {
        if (globalThis.navigator?.clipboard?.writeText) {
            try {
                await globalThis.navigator.clipboard.writeText(text);
                return;
            }
            catch {
                // Fall through for browsers that expose the Clipboard API but deny access.
            }
        }
        const textarea = document.createElement('textarea');
        textarea.value = text;
        textarea.setAttribute('readonly', '');
        textarea.style.position = 'fixed';
        textarea.style.opacity = '0';
        textarea.style.pointerEvents = 'none';
        container.append(textarea);
        textarea.select();
        let copied = false;
        try {
            copied = document.execCommand('copy');
        }
        finally {
            textarea.remove();
        }
        if (!copied)
            throw new Error('Clipboard access is unavailable');
    }
    async function copyCodeBlock(button, content) {
        button.disabled = true;
        try {
            await writeClipboardText(content);
            button.textContent = 'Copied';
            button.setAttribute('aria-label', 'Code copied');
        }
        catch {
            button.textContent = 'Copy failed';
            button.setAttribute('aria-label', 'Copy code failed');
        }
        finally {
            button.disabled = false;
            window.clearTimeout(button.copyResetTimer);
            button.copyResetTimer = window.setTimeout(() => {
                button.textContent = 'Copy';
                button.setAttribute('aria-label', 'Copy code block');
            }, 1600);
        }
    }
    function appendCodeBlock(parent, content, info, closed = true) {
        const block = document.createElement('div');
        block.className = 'code-block';
        const toolbar = document.createElement('div');
        toolbar.className = 'code-block-toolbar';
        const languageLabel = document.createElement('span');
        languageLabel.className = 'code-block-language';
        const copyButton = document.createElement('button');
        copyButton.className = 'code-copy-button';
        copyButton.type = 'button';
        copyButton.textContent = 'Copy';
        copyButton.setAttribute('aria-label', 'Copy code block');
        copyButton.setAttribute('aria-live', 'polite');
        copyButton.addEventListener('click', () => copyCodeBlock(copyButton, block.querySelector('code')?.textContent || ''));
        const pre = document.createElement('pre');
        const code = document.createElement('code');
        const language = info.trim().split(/\s+/, 1)[0];
        if (/^[a-z0-9_+-]+$/i.test(language)) {
            pre.dataset.language = language;
            code.className = `language-${language.toLowerCase()}`;
        }
        languageLabel.textContent = language || 'Code';
        code.textContent = content;
        pre.append(code);
        toolbar.append(languageLabel, copyButton);
        block.append(toolbar, pre);
        if (language.toLowerCase() === 'mermaid') {
            block.classList.add('mermaid-block');
            block.dataset.closed = String(closed);
            const preview = document.createElement('div');
            preview.className = 'mermaid-preview';
            preview.hidden = true;
            block.append(preview);
        }
        parent.append(block);
    }
    let mermaidLibrary = null;
    let mermaidDiagramID = 0;
    const mermaidRenders = new WeakMap();
    function loadMermaid() {
        if (!mermaidLibrary) {
            mermaidLibrary = new Promise((resolve, reject) => {
                const script = document.createElement('script');
                script.src = '/assets/mermaid.min.js';
                script.onload = () => resolve(mermaid);
                script.onerror = () => {
                    mermaidLibrary = null;
                    script.remove();
                    reject(new Error('Unable to load Mermaid'));
                };
                document.head.append(script);
            }).then(library => {
                library.initialize({ startOnLoad: false, securityLevel: 'strict', htmlLabels: false, suppressErrorRendering: true });
                return library;
            });
        }
        return mermaidLibrary;
    }
    function renderMermaidBlocks(element) {
        for (const block of element.querySelectorAll('.mermaid-block')) {
            const code = block.querySelector('code');
            const pre = block.querySelector('pre');
            const preview = block.querySelector('.mermaid-preview');
            const source = code.textContent || '';
            const previous = mermaidRenders.get(block);
            if (previous?.source === source) {
                pre.hidden = previous.status === 'rendered';
                continue;
            }
            pre.hidden = false;
            preview.hidden = true;
            preview.replaceChildren();
            mermaidRenders.delete(block);
            if (block.dataset.closed !== 'true' && element.classList.contains('is-streaming'))
                continue;
            const render = { source, status: 'pending' };
            mermaidRenders.set(block, render);
            void (async () => {
                try {
                    const library = await loadMermaid();
                    const container = document.createElement('div');
                    container.className = 'mermaid-render-target';
                    container.setAttribute('aria-hidden', 'true');
                    document.body.append(container);
                    let svg;
                    try {
                        ({ svg } = await library.render(`mermaid-diagram-${++mermaidDiagramID}`, source, container));
                    }
                    finally {
                        container.remove();
                    }
                    if (mermaidRenders.get(block) !== render || !element.contains(block))
                        return;
                    // An SVG image isolates diagram markup and styles from the Console document.
                    const image = document.createElement('img');
                    const pinToBottom = elements.messages.contains(element) &&
                        (state.replayingHistory ? state.pinHistoryToBottom : messagesNearBottom());
                    image.alt = 'Mermaid diagram';
                    image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`;
                    image.addEventListener('load', () => {
                        if (pinToBottom && elements.messages.contains(element))
                            scheduleBottomAnchor();
                    });
                    preview.replaceChildren(image);
                    preview.hidden = false;
                    pre.hidden = true;
                    render.status = 'rendered';
                }
                catch {
                    if (mermaidRenders.get(block) !== render || !element.contains(block))
                        return;
                    preview.textContent = 'Unable to render Mermaid diagram';
                    preview.hidden = false;
                    render.status = 'failed';
                }
            })();
        }
    }
    function createInlineScanBudget(value) {
        // Bound repeated delimiter and link searches; exhausted parses render the remainder as plain text.
        return { remaining: Math.max(1024, value.length * 8), exhausted: false };
    }
    function findWithBudget(value, search, start, scanBudget) {
        if (scanBudget.exhausted || scanBudget.remaining <= 0) {
            scanBudget.exhausted = true;
            return -1;
        }
        const match = value.indexOf(search, start);
        const scanned = Math.max(0, (match < 0 ? value.length : match + search.length) - start);
        if (scanned > scanBudget.remaining) {
            scanBudget.remaining = 0;
            scanBudget.exhausted = true;
            return -1;
        }
        scanBudget.remaining -= scanned;
        return match;
    }
    function consumeScanBudget(scanBudget, amount = 1) {
        if (scanBudget.exhausted || amount > scanBudget.remaining) {
            scanBudget.remaining = 0;
            scanBudget.exhausted = true;
            return false;
        }
        scanBudget.remaining -= amount;
        return true;
    }
    function findMarkdownLink(value, start, scanBudget) {
        const labelEnd = findWithBudget(value, '](', start + 1, scanBudget);
        if (labelEnd < 0)
            return null;
        let parentheses = 0;
        for (let index = labelEnd + 2; index < value.length; index++) {
            if (!consumeScanBudget(scanBudget))
                return null;
            if (value[index] === '\\') {
                index++;
                continue;
            }
            if (value[index] === '(')
                parentheses++;
            if (value[index] !== ')')
                continue;
            if (parentheses > 0) {
                parentheses--;
                continue;
            }
            const target = value.slice(labelEnd + 2, index).trim();
            const destination = target.match(/^<([^>]+)>|^(\S+)/);
            if (!destination)
                return null;
            return {
                end: index + 1,
                href: destination[1] || destination[2],
                label: value.slice(start + 1, labelEnd),
            };
        }
        return null;
    }
    function isAlphanumeric(character) {
        return Boolean(character) && /[\p{L}\p{N}]/u.test(character);
    }
    function isExactDelimiterRun(value, index, marker) {
        return value[index - 1] !== marker[0] && value[index + marker.length] !== marker[0];
    }
    function canOpenDelimiter(value, index, marker) {
        const before = value[index - 1] || '';
        const after = value[index + marker.length] || '';
        if (!isExactDelimiterRun(value, index, marker) || !after || /\s/u.test(after))
            return false;
        return marker[0] !== '_' || !isAlphanumeric(before) || !isAlphanumeric(after);
    }
    function findClosingDelimiter(value, index, marker, scanBudget) {
        let closing = findWithBudget(value, marker, index + marker.length, scanBudget);
        while (closing >= 0) {
            const before = value[closing - 1] || '';
            const after = value[closing + marker.length] || '';
            const intrawordUnderscore = marker[0] === '_' && isAlphanumeric(before) && isAlphanumeric(after);
            if (isExactDelimiterRun(value, closing, marker) && before && !/\s/u.test(before) && !intrawordUnderscore)
                return closing;
            closing = findWithBudget(value, marker, closing + marker.length, scanBudget);
        }
        return -1;
    }
    function appendWorkspaceImage(parent, base, href, label) {
        if (!base || !/\.(?:png|jpe?g)$/i.test(href) || /^(?:[a-z][a-z0-9+.-]*:|\/\/)|[?#\\]/i.test(href))
            return false;
        let url;
        try {
            url = base + encodeURIComponent(decodeURIComponent(href));
        }
        catch {
            return false;
        }
        const link = document.createElement('a');
        link.href = url;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        const image = document.createElement('img');
        image.className = 'workspace-image';
        image.loading = 'lazy';
        image.alt = label || href;
        image.src = url;
        const pinToBottom = state.replayingHistory ? state.pinHistoryToBottom : messagesNearBottom();
        image.addEventListener('load', () => {
            if (!elements.messages.contains(image))
                return;
            if (pinToBottom)
                scheduleBottomAnchor();
            updateJumpToLatest();
        });
        link.append(image);
        parent.append(link);
        return true;
    }
    function appendInlineMarkdown(parent, value, imageBase = '', depth = 0, allowLinks = true, budget = null) {
        if (depth > 20) {
            parent.append(document.createTextNode(value));
            return;
        }
        const scanBudget = budget || createInlineScanBudget(value);
        const delimiters = [
            ['***', ['strong', 'em']],
            ['___', ['strong', 'em']],
            ['**', ['strong']],
            ['__', ['strong']],
            ['~~', ['del']],
            ['*', ['em']],
            ['_', ['em']],
        ];
        const escapedPunctuation = String.raw `\\` + '`*{}[]()#+-.!_>|';
        let textStart = 0;
        let index = 0;
        const appendTextBefore = (end) => {
            if (end > textStart)
                parent.append(document.createTextNode(value.slice(textStart, end)));
        };
        while (index < value.length) {
            if (value[index] === '\\' && index + 1 < value.length && escapedPunctuation.includes(value[index + 1])) {
                appendTextBefore(index);
                parent.append(document.createTextNode(value[index + 1]));
                index += 2;
                textStart = index;
                continue;
            }
            if (value[index] === '`') {
                let markerEnd = index + 1;
                while (value[markerEnd] === '`')
                    markerEnd++;
                if (!consumeScanBudget(scanBudget, markerEnd - index))
                    break;
                const marker = value.slice(index, markerEnd);
                const closing = findWithBudget(value, marker, markerEnd, scanBudget);
                if (scanBudget.exhausted)
                    break;
                if (closing >= markerEnd) {
                    appendTextBefore(index);
                    const code = document.createElement('code');
                    code.className = 'inline-code';
                    code.textContent = value.slice(markerEnd, closing).replace(/\n/g, ' ');
                    parent.append(code);
                    index = closing + marker.length;
                    textStart = index;
                    continue;
                }
                index = markerEnd;
                continue;
            }
            const imageMarker = value.startsWith('![', index);
            if (allowLinks && ((imageBase && imageMarker) || (value[index] === '[' && value[index - 1] !== '!'))) {
                const markdownLink = findMarkdownLink(value, imageMarker ? index + 1 : index, scanBudget);
                if (scanBudget.exhausted)
                    break;
                if (markdownLink) {
                    const holder = document.createDocumentFragment();
                    if (appendWorkspaceImage(holder, imageBase, markdownLink.href, markdownLink.label) ||
                        (!imageMarker && appendLink(holder, markdownLink.href, markdownLink.label, depth, scanBudget))) {
                        appendTextBefore(index);
                        parent.append(holder);
                        index = markdownLink.end;
                        textStart = index;
                        continue;
                    }
                }
            }
            const possibleScheme = value.slice(index, index + 8).toLowerCase();
            if (allowLinks && (possibleScheme.startsWith('http://') || possibleScheme.startsWith('https://'))) {
                const match = value.slice(index).match(/^https?:\/\/[^\s<>"']+/i);
                if (match) {
                    const linkText = trimURLSuffix(match[0]);
                    const holder = document.createDocumentFragment();
                    if (appendLink(holder, linkText, linkText, depth, scanBudget)) {
                        appendTextBefore(index);
                        parent.append(holder);
                        index += linkText.length;
                        textStart = index;
                        continue;
                    }
                }
            }
            let matchedDelimiter = false;
            for (const [marker, tags] of delimiters) {
                if (!value.startsWith(marker, index) || !canOpenDelimiter(value, index, marker))
                    continue;
                const closing = findClosingDelimiter(value, index, marker, scanBudget);
                if (scanBudget.exhausted)
                    break;
                if (closing <= index + marker.length)
                    continue;
                appendTextBefore(index);
                const element = document.createElement(tags[0]);
                let contentParent = element;
                for (const tag of tags.slice(1)) {
                    const nested = document.createElement(tag);
                    contentParent.append(nested);
                    contentParent = nested;
                }
                appendInlineMarkdown(contentParent, value.slice(index + marker.length, closing), imageBase, depth + 1, allowLinks, scanBudget);
                parent.append(element);
                index = closing + marker.length;
                textStart = index;
                matchedDelimiter = true;
                break;
            }
            if (scanBudget.exhausted)
                break;
            if (matchedDelimiter)
                continue;
            index++;
        }
        appendTextBefore(value.length);
    }
    function matchFence(line) {
        const match = line.match(/^ {0,3}(`{3,}|~{3,})(.*)$/);
        if (!match || (match[1][0] === '`' && match[2].includes('`')))
            return null;
        return { marker: match[1], info: match[2].trim() };
    }
    function isClosingFence(line, marker) {
        const value = line.replace(/^ {0,3}/, '');
        let markerEnd = 0;
        while (value[markerEnd] === marker[0])
            markerEnd++;
        return markerEnd >= marker.length && value.slice(markerEnd).trim() === '';
    }
    function matchListItem(line) {
        const match = line.match(/^( {0,3})([-+*]|\d+[.)])[\t ]+(.*)$/);
        if (!match)
            return null;
        const ordered = /^\d/.test(match[2]);
        return {
            indent: match[1].length,
            ordered,
            start: ordered ? Number.parseInt(match[2], 10) : 1,
            text: match[3],
        };
    }
    function isHorizontalRule(line) {
        const compact = line.trim().replace(/[\t ]/g, '');
        return compact.length >= 3 && (/^\*+$/.test(compact) || /^-+$/.test(compact) || /^_+$/.test(compact));
    }
    const maxMarkdownTableCells = 10000;
    function unescapeTablePipes(value) {
        return value.replaceAll('\\|', '|');
    }
    function matchingCodeSpanEnds(value) {
        const runsByLength = new Map();
        for (let index = 0; index < value.length;) {
            if (value[index] !== '`') {
                index++;
                continue;
            }
            let end = index + 1;
            while (value[end] === '`')
                end++;
            const length = end - index;
            let backslashes = 0;
            for (let previous = index - 1; previous >= 0 && value[previous] === '\\'; previous--)
                backslashes++;
            if (!runsByLength.has(length))
                runsByLength.set(length, []);
            runsByLength.get(length).push({ start: index, end, escaped: backslashes % 2 === 1 });
            index = end;
        }
        const matches = new Map();
        for (const runs of runsByLength.values()) {
            for (let index = 0; index + 1 < runs.length; index++) {
                if (!runs[index].escaped)
                    matches.set(runs[index].start, runs[index + 1].end);
            }
        }
        return matches;
    }
    function splitTableRow(line) {
        const value = line.trim();
        const codeSpanEnds = matchingCodeSpanEnds(value);
        const cells = [];
        let cell = '';
        let hasSeparator = false;
        let trailingSeparator = false;
        for (let index = 0; index < value.length;) {
            const codeSpanEnd = codeSpanEnds.get(index);
            if (codeSpanEnd !== undefined) {
                cell += unescapeTablePipes(value.slice(index, codeSpanEnd));
                index = codeSpanEnd;
                trailingSeparator = false;
                continue;
            }
            if (value[index] === '\\' && index + 1 < value.length) {
                cell += value[index + 1] === '|' ? '|' : value.slice(index, index + 2);
                index += 2;
                trailingSeparator = false;
                continue;
            }
            if (value[index] === '|') {
                cells.push(cell.trim());
                cell = '';
                hasSeparator = true;
                trailingSeparator = true;
                index++;
                continue;
            }
            cell += value[index];
            trailingSeparator = false;
            index++;
        }
        cells.push(cell.trim());
        if (!hasSeparator)
            return null;
        if (value.startsWith('|'))
            cells.shift();
        if (trailingSeparator)
            cells.pop();
        return cells;
    }
    function tableAlignments(line) {
        const cells = splitTableRow(line);
        if (!cells || cells.length === 0)
            return null;
        const alignments = [];
        for (const cell of cells) {
            if (!/^:?-+:?$/.test(cell))
                return null;
            if (cell.startsWith(':') && cell.endsWith(':'))
                alignments.push('center');
            else if (cell.endsWith(':'))
                alignments.push('right');
            else if (cell.startsWith(':'))
                alignments.push('left');
            else
                alignments.push('');
        }
        return alignments;
    }
    function matchTable(lines, index) {
        if (index + 1 >= lines.length)
            return null;
        const headers = splitTableRow(lines[index]);
        const alignments = tableAlignments(lines[index + 1]);
        if (!headers || !alignments || headers.length !== alignments.length)
            return null;
        const rows = [];
        let renderedCells = headers.length;
        let oversized = renderedCells > maxMarkdownTableCells;
        let next = index + 2;
        while (next < lines.length && !startsMarkdownBlock(lines[next])) {
            if (!oversized) {
                const cells = splitTableRow(lines[next]) || [lines[next].trim()];
                if (renderedCells > maxMarkdownTableCells - headers.length) {
                    oversized = true;
                    rows.length = 0;
                }
                else {
                    rows.push(headers.map((_, cellIndex) => cells[cellIndex] || ''));
                    renderedCells += headers.length;
                }
            }
            next++;
        }
        return { headers, alignments, rows, next, oversized };
    }
    function appendTable(parent, tableData, imageBase) {
        const container = document.createElement('div');
        container.className = 'markdown-table-container';
        const table = document.createElement('table');
        const head = document.createElement('thead');
        const headerRow = document.createElement('tr');
        tableData.headers.forEach((value, index) => {
            const header = document.createElement('th');
            if (tableData.alignments[index])
                header.className = `table-align-${tableData.alignments[index]}`;
            appendInlineMarkdown(header, value, imageBase);
            headerRow.append(header);
        });
        head.append(headerRow);
        table.append(head);
        if (tableData.rows.length > 0) {
            const body = document.createElement('tbody');
            for (const row of tableData.rows) {
                const tableRow = document.createElement('tr');
                row.forEach((value, index) => {
                    const cell = document.createElement('td');
                    if (tableData.alignments[index])
                        cell.className = `table-align-${tableData.alignments[index]}`;
                    appendInlineMarkdown(cell, value, imageBase);
                    tableRow.append(cell);
                });
                body.append(tableRow);
            }
            table.append(body);
        }
        container.append(table);
        parent.append(container);
    }
    function startsMarkdownBlock(line) {
        return line.trim() === '' || Boolean(matchFence(line)) || /^ {0,3}#{1,6}(?:[\t ]|$)/.test(line) ||
            /^ {0,3}>/.test(line) || Boolean(matchListItem(line)) || /^( {4}|\t)/.test(line) || isHorizontalRule(line);
    }
    function appendMarkdownBlocks(parent, value, imageBase, depth = 0) {
        const lines = value.replace(/\r\n?/g, '\n').split('\n');
        let index = 0;
        while (index < lines.length) {
            if (lines[index].trim() === '') {
                index++;
                continue;
            }
            const fence = matchFence(lines[index]);
            if (fence) {
                const codeLines = [];
                index++;
                while (index < lines.length && !isClosingFence(lines[index], fence.marker)) {
                    codeLines.push(lines[index]);
                    index++;
                }
                const closed = index < lines.length;
                if (closed)
                    index++;
                appendCodeBlock(parent, codeLines.join('\n'), fence.info, closed);
                continue;
            }
            if (/^( {4}|\t)/.test(lines[index])) {
                const codeLines = [];
                while (index < lines.length && (/^( {4}|\t)/.test(lines[index]) || lines[index].trim() === '')) {
                    codeLines.push(lines[index].replace(/^( {4}|\t)/, ''));
                    index++;
                }
                appendCodeBlock(parent, codeLines.join('\n'), '');
                continue;
            }
            const heading = lines[index].match(/^ {0,3}(#{1,6})([\t ]+.*|[\t ]*)$/);
            if (heading) {
                const element = document.createElement(`h${heading[1].length}`);
                const headingText = (heading[2] || '').replace(/[\t ]+#+[\t ]*$/, '').trim();
                appendInlineMarkdown(element, headingText, imageBase);
                parent.append(element);
                index++;
                continue;
            }
            if (isHorizontalRule(lines[index])) {
                parent.append(document.createElement('hr'));
                index++;
                continue;
            }
            if (/^ {0,3}>/.test(lines[index])) {
                const quoteLines = [];
                while (index < lines.length) {
                    const quote = lines[index].match(/^ {0,3}>[\t ]?(.*)$/);
                    if (!quote)
                        break;
                    quoteLines.push(quote[1]);
                    index++;
                }
                const blockquote = document.createElement('blockquote');
                if (depth < 20)
                    appendMarkdownBlocks(blockquote, quoteLines.join('\n'), imageBase, depth + 1);
                else
                    appendInlineMarkdown(blockquote, quoteLines.join('\n'), imageBase, depth + 1);
                parent.append(blockquote);
                continue;
            }
            const firstItem = matchListItem(lines[index]);
            if (firstItem) {
                const list = document.createElement(firstItem.ordered ? 'ol' : 'ul');
                if (firstItem.ordered && firstItem.start !== 1)
                    list.start = firstItem.start;
                while (index < lines.length) {
                    const item = matchListItem(lines[index]);
                    if (!item || item.ordered !== firstItem.ordered || item.indent !== firstItem.indent)
                        break;
                    const itemLines = [item.text];
                    index++;
                    const continuationIndent = item.indent + 2;
                    while (index < lines.length && lines[index].startsWith(' '.repeat(continuationIndent))) {
                        itemLines.push(lines[index].slice(continuationIndent));
                        index++;
                    }
                    const listItem = document.createElement('li');
                    const task = itemLines[0].match(/^\[([ xX])\][\t ]+(.*)$/);
                    if (task) {
                        list.classList.add('task-list');
                        listItem.className = 'task-list-item';
                        const checkbox = document.createElement('input');
                        checkbox.type = 'checkbox';
                        checkbox.defaultChecked = task[1].toLowerCase() === 'x';
                        checkbox.disabled = true;
                        listItem.append(checkbox);
                        itemLines[0] = task[2];
                    }
                    if (depth < 20)
                        appendMarkdownBlocks(listItem, itemLines.join('\n'), imageBase, depth + 1);
                    else
                        appendInlineMarkdown(listItem, itemLines.join('\n'), imageBase, depth + 1);
                    list.append(listItem);
                }
                parent.append(list);
                continue;
            }
            const table = matchTable(lines, index);
            if (table) {
                if (table.oversized) {
                    const paragraph = document.createElement('p');
                    paragraph.textContent = lines.slice(index, table.next).join('\n');
                    parent.append(paragraph);
                }
                else {
                    appendTable(parent, table, imageBase);
                }
                index = table.next;
                continue;
            }
            const paragraphLines = [lines[index]];
            index++;
            while (index < lines.length && !startsMarkdownBlock(lines[index])) {
                paragraphLines.push(lines[index]);
                index++;
            }
            const paragraph = document.createElement('p');
            appendInlineMarkdown(paragraph, paragraphLines.join('\n'), imageBase);
            parent.append(paragraph);
        }
    }
    function reconcileMarkdownChildren(parent, rendered) {
        const currentChildren = Array.from(parent.childNodes);
        const renderedChildren = Array.from(rendered.childNodes);
        renderedChildren.forEach((next, index) => {
            const current = currentChildren[index];
            if (!current) {
                parent.appendChild(next);
            }
            else if (current.nodeName !== next.nodeName ||
                (current instanceof Element && next instanceof Element && current.className !== next.className)) {
                parent.replaceChild(next, current);
            }
            else if (current instanceof Text && next instanceof Text) {
                if (current.data === next.data)
                    return;
                if (next.data.startsWith(current.data))
                    current.appendData(next.data.slice(current.data.length));
                else
                    current.data = next.data;
            }
            else if (current instanceof Element && next instanceof Element) {
                // Copy feedback and its reset timer belong to the mounted button.
                if (current.classList.contains('code-copy-button'))
                    return;
                if (current.classList.contains('mermaid-preview'))
                    return;
                if (current instanceof HTMLInputElement && next instanceof HTMLInputElement)
                    current.checked = next.checked;
                if (current.isEqualNode(next))
                    return;
                for (const name of current.getAttributeNames()) {
                    if (!next.hasAttribute(name))
                        current.removeAttribute(name);
                }
                for (const name of next.getAttributeNames()) {
                    if (current.getAttribute(name) !== next.getAttribute(name))
                        current.setAttribute(name, next.getAttribute(name));
                }
                reconcileMarkdownChildren(current, next);
            }
        });
        for (const current of currentChildren.slice(renderedChildren.length))
            parent.removeChild(current);
    }
    function renderMessageMarkdown(element, text, imageBase = '') {
        const fragment = document.createDocumentFragment();
        appendMarkdownBlocks(fragment, text || '', imageBase);
        reconcileMarkdownChildren(element, fragment);
        renderMermaidBlocks(element);
    }
    function completedAssistantText(eventText, streamedText) {
        return eventText || streamedText || '';
    }
    function sessionRequestID(prefix) {
        if (globalThis.crypto?.randomUUID)
            return `${prefix}-${globalThis.crypto.randomUUID()}`;
        return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    }
    function sessionHistoryRequestID() {
        return sessionRequestID('history');
    }
    function renderHistoryControl() {
        let control = elements.messages.querySelector('.history-page-control');
        if (!state.historyCursor && !state.historyPageLoading) {
            if (control)
                control.remove();
            return;
        }
        if (!control) {
            control = document.createElement('div');
            control.className = 'history-page-control';
            const button = document.createElement('button');
            button.type = 'button';
            button.addEventListener('click', requestOlderHistory);
            control.append(button);
        }
        const button = control.querySelector('button');
        if (!button)
            return;
        button.disabled = state.historyPageLoading || !state.socket || state.socket.readyState !== 1;
        button.textContent = state.historyPageLoading ? 'Loading earlier messages…' : 'Load earlier messages';
        elements.messages.prepend(control);
    }
    function cancelOlderHistoryPage() {
        if (state.promptJumpTarget)
            stopPromptJump('Could not load messages for this prompt; try again');
        state.historyPageLoading = false;
        state.historyPageReading = false;
        state.historyPageCursor = '';
        state.historyPageEvents = [];
        state.historyRequestID = '';
        renderHistoryControl();
    }
    function requestOlderHistory() {
        if (state.historyPageLoading || !state.historyCursor || !state.socket || state.socket.readyState !== 1)
            return;
        const requestID = sessionHistoryRequestID();
        state.historyPageLoading = true;
        state.historyRequestID = requestID;
        renderHistoryControl();
        try {
            state.socket.send(JSON.stringify({ type: 'history', requestId: requestID, historyCursor: state.historyCursor }));
        }
        catch (error) {
            cancelOlderHistoryPage();
            showToast(`Could not load earlier messages: ${errorMessage(error)}`);
        }
    }
    function applyHistoryState(historyState) {
        if (!historyState)
            return;
        const activeTurnID = historyState.activeTurnId || '';
        if (activeTurnID) {
            const projectedBubble = state.assistantSegmentByTurn.get('current');
            const projectedText = state.assistantTextByTurn.get('current');
            if (projectedBubble)
                state.assistantSegmentByTurn.set(activeTurnID, projectedBubble);
            if (projectedText !== undefined)
                state.assistantTextByTurn.set(activeTurnID, projectedText);
            state.assistantSegmentByTurn.delete('current');
            state.assistantTextByTurn.delete('current');
        }
        if (state.currentView)
            state.currentView.progress = historyState.progress;
        state.activeTurn = Boolean(activeTurnID);
        state.activeTurnID = activeTurnID;
        const startedAt = Date.parse(historyState.activeTurnStarted || '');
        state.activeTurnStartedAt = Number.isNaN(startedAt) ? 0 : startedAt;
        state.waitingForInput = Boolean(historyState.waitingForInput);
        state.interrupting = Boolean(historyState.turnInterrupting);
        elements.pending.replaceChildren();
        elements.pending.hidden = true;
        state.pendingMessage = null;
        if (historyState.pendingTurn) {
            const turn = historyState.pendingTurn;
            renderPendingUser({
                type: 'user.message',
                turnId: turn.turnId,
                text: turn.text,
                revision: turn.revision,
                attachments: turn.attachments || [],
            });
        }
        refreshSessionProgress();
        updateComposerAction();
    }
    function flushDeferredHistoryRendering() {
        for (const block of state.diffs.values()) {
            if (!block.dirty)
                continue;
            renderDiffBlock(block, block.openFirst);
            block.dirty = false;
            block.openFirst = false;
        }
    }
    function replayOlderHistoryPage(events) {
        const messages = elements.messages;
        const previousHeight = Number(messages.scrollHeight) || 0;
        const previousTop = Number(messages.scrollTop) || 0;
        const page = document.createElement('div');
        const live = {
            promptSuggestion: state.promptSuggestion,
            progress: state.currentView?.progress,
            activeTurn: state.activeTurn,
            activeTurnID: state.activeTurnID,
            activeTurnStartedAt: state.activeTurnStartedAt,
            waitingForInput: state.waitingForInput,
            interrupting: state.interrupting,
            runtimeRecoveryActive: state.runtimeRecoveryActive,
            replayingHistory: state.replayingHistory,
            pinHistoryToBottom: state.pinHistoryToBottom,
            lastEventID: state.lastEventID,
            assistantSegmentByTurn: state.assistantSegmentByTurn,
            assistantTextByTurn: state.assistantTextByTurn,
        };
        elements.messages = page;
        state.assistantSegmentByTurn = new Map();
        state.assistantTextByTurn = new Map();
        state.activeTurn = false;
        state.activeTurnID = '';
        state.activeTurnStartedAt = 0;
        state.replayingHistory = true;
        state.pinHistoryToBottom = false;
        for (const event of events)
            handleEvent(event);
        flushDeferredHistoryRendering();
        const rendered = moveChildren(page);
        elements.messages = messages;
        state.promptSuggestion = live.promptSuggestion;
        if (state.currentView)
            state.currentView.progress = live.progress;
        state.activeTurn = live.activeTurn;
        state.activeTurnID = live.activeTurnID;
        state.activeTurnStartedAt = live.activeTurnStartedAt;
        state.waitingForInput = live.waitingForInput;
        state.interrupting = live.interrupting;
        state.runtimeRecoveryActive = live.runtimeRecoveryActive;
        state.replayingHistory = live.replayingHistory;
        state.pinHistoryToBottom = live.pinHistoryToBottom;
        state.lastEventID = live.lastEventID;
        state.assistantSegmentByTurn = live.assistantSegmentByTurn;
        state.assistantTextByTurn = live.assistantTextByTurn;
        messages.prepend(rendered);
        renderHistoryControl();
        const scrollBehavior = messages.style.scrollBehavior;
        messages.style.scrollBehavior = 'auto';
        messages.scrollTop = Math.max(0, previousTop + (Number(messages.scrollHeight) || 0) - previousHeight);
        state.messagesScrollTop = messages.scrollTop;
        messages.style.scrollBehavior = scrollBehavior;
        updateCurrentRequest();
        updateJumpToLatest();
        refreshSessionProgress();
        updateComposerAction();
    }
    function finishOlderHistoryPage(event) {
        if (event.requestId !== state.historyRequestID)
            return;
        const events = state.historyPageEvents;
        state.historyCursor = state.historyPageCursor;
        state.historyPageLoading = false;
        state.historyPageReading = false;
        state.historyPageCursor = '';
        state.historyPageEvents = [];
        state.historyRequestID = '';
        if (state.currentView)
            state.currentView.historyCursor = state.historyCursor;
        replayOlderHistoryPage(events);
        continuePromptJump();
    }
    function finishHistoryReplay(historyState) {
        const pinToBottom = state.pinHistoryToBottom;
        state.lastEventID = Math.max(state.lastEventID, state.historyLastEventID);
        applyHistoryState(historyState);
        state.replayingHistory = false;
        flushDeferredHistoryRendering();
        if (state.currentView) {
            state.currentView.historyLoaded = true;
            state.currentView.lastEventID = state.lastEventID;
            state.currentView.historyCursor = state.historyCursor;
        }
        ensureConversation();
        renderHistoryControl();
        if (pinToBottom)
            scheduleBottomAnchor();
        state.pinHistoryToBottom = false;
        updateCurrentRequest();
        updateJumpToLatest();
        continuePromptJump();
        scheduleCompletionRead();
    }
    function openPromptHistory() {
        if (!state.selected || !state.socket || state.socket.readyState !== WebSocket.OPEN)
            return;
        state.promptJumpTarget = null;
        state.promptsCursor = '';
        state.promptsRequestID = '';
        elements.promptsTitle.textContent = `Prompt history · ${sessionDisplayName(state.selected)}`;
        elements.promptsList.replaceChildren();
        elements.promptsDialog.showModal();
        requestPromptHistory();
    }
    function closePromptHistory() {
        state.promptJumpTarget = null;
        state.promptsRequestID = '';
        state.promptsCursor = '';
        elements.promptsDialog.close();
        elements.promptsList.replaceChildren();
    }
    function stopPromptJump(message) {
        state.promptJumpTarget = null;
        elements.promptsStatus.textContent = message;
        elements.promptsMore.disabled = false;
    }
    function jumpToPrompt(prompt) {
        state.promptJumpTarget = prompt;
        state.pinHistoryToBottom = false;
        elements.promptsStatus.textContent = `Loading messages for prompt ${prompt.id}…`;
        elements.promptsMore.disabled = true;
        continuePromptJump();
    }
    function continuePromptJump() {
        const prompt = state.promptJumpTarget;
        if (!prompt || state.replayingHistory || state.historyPageLoading)
            return;
        const rows = [...elements.messages.querySelectorAll('.event-row.user')];
        const row = rows.find(row => row.dataset.eventId === String(prompt.id)) ||
            rows.find(row => prompt.turnId && row.dataset.turnId === prompt.turnId);
        const pending = state.pendingMessage;
        const target = row || (pending && (pending.event.id === prompt.id || (prompt.turnId && pending.event.turnId === prompt.turnId))
            ? pending.item : null);
        if (target) {
            pauseMessagesScroll();
            closePromptHistory();
            setActiveView('conversation');
            hideCurrentRequest();
            target.tabIndex = -1;
            target.focus({ preventScroll: true });
            target.scrollIntoView({ behavior: 'instant', block: 'start' });
            return;
        }
        if (!state.historyCursor) {
            stopPromptJump('This prompt is no longer available in the conversation');
            return;
        }
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
            stopPromptJump('Session is disconnected');
            return;
        }
        requestOlderHistory();
    }
    function requestPromptHistory() {
        if (state.promptJumpTarget || state.promptsRequestID || !state.socket || state.socket.readyState !== WebSocket.OPEN)
            return;
        state.promptsRequestID = sessionRequestID('prompts');
        elements.promptsStatus.textContent = 'Loading prompts…';
        elements.promptsMore.disabled = true;
        elements.promptsMore.hidden = false;
        try {
            state.socket.send(JSON.stringify({ type: 'prompts', requestId: state.promptsRequestID, historyCursor: state.promptsCursor }));
        }
        catch (error) {
            receivePromptHistory({ type: 'error', requestId: state.promptsRequestID, text: errorMessage(error) });
        }
    }
    function receivePromptHistory(event) {
        if (!state.promptsRequestID || event.requestId !== state.promptsRequestID)
            return;
        state.promptsRequestID = '';
        elements.promptsMore.disabled = false;
        if (event.type === 'error') {
            state.promptJumpTarget = null;
            state.promptsCursor = '';
            elements.promptsList.replaceChildren();
            elements.promptsStatus.textContent = event.text || 'Could not load prompts';
            elements.promptsMore.textContent = 'Reload prompts';
            return;
        }
        state.promptsCursor = event.historyCursor || '';
        for (const prompt of [...(event.prompts || [])].reverse()) {
            const item = document.createElement('article');
            item.className = 'prompt-history-item';
            const heading = document.createElement('div');
            heading.className = 'prompt-history-heading';
            const label = document.createElement('span');
            label.textContent = `Prompt ${prompt.id}${prompt.timestamp ? ` · ${new Date(prompt.timestamp).toLocaleString()}` : ''}`;
            heading.append(label);
            const jump = document.createElement('button');
            jump.type = 'button';
            jump.className = 'secondary-button';
            jump.textContent = 'Jump to message';
            jump.addEventListener('click', () => jumpToPrompt(prompt));
            heading.append(jump);
            const deliveries = agoraMessages(prompt);
            const text = document.createElement(deliveries ? 'div' : 'pre');
            text.className = 'prompt-history-text';
            if (deliveries)
                renderAgoraMessages(text, deliveries);
            else
                text.textContent = prompt.text;
            item.append(heading, text);
            if (prompt.attachments?.length) {
                const attachments = document.createElement('p');
                attachments.textContent = `Attachments: ${prompt.attachments.map(attachment => attachment.name).join(', ')}`;
                item.append(attachments);
            }
            if (prompt.text) {
                const copy = document.createElement('button');
                copy.type = 'button';
                copy.className = 'secondary-button';
                copy.textContent = deliveries ? 'Copy XML' : 'Copy text';
                copy.addEventListener('click', async () => {
                    try {
                        await writeClipboardText(prompt.text, elements.promptsDialog);
                        showToast('Prompt copied');
                    }
                    catch (error) {
                        showToast(errorMessage(error));
                    }
                });
                const reuse = document.createElement('button');
                reuse.type = 'button';
                reuse.className = 'secondary-button';
                reuse.textContent = deliveries ? 'Use XML' : 'Use text';
                reuse.addEventListener('click', () => {
                    elements.input.value += `${elements.input.value ? '\n\n' : ''}${prompt.text}`;
                    savePromptDraft(state.selected);
                    resizeComposer();
                    updateComposerAction();
                    closePromptHistory();
                    elements.input.focus();
                });
                heading.append(copy, reuse);
            }
            elements.promptsList.append(item);
        }
        elements.promptsMore.textContent = 'Load earlier prompts';
        elements.promptsMore.hidden = !state.promptsCursor;
        elements.promptsStatus.textContent = !elements.promptsList.hasChildNodes()
            ? 'No retained prompts.'
            : (state.promptsCursor ? '' : 'All retained prompts are loaded.');
        if (state.promptJumpTarget) {
            elements.promptsStatus.textContent = `Loading messages for prompt ${state.promptJumpTarget.id}…`;
            elements.promptsMore.disabled = true;
        }
    }
    function handleEvent(event) {
        if (event.type === 'error' && event.subsessionId && event.subsessionId === selectedSubsession()) {
            showToast(event.text || 'Subsession is unavailable');
            selectSession(state.selected, false, { subsessionID: '' });
            return;
        }
        if (event.type === 'subsessions' || (event.type === 'error' && event.requestId === state.subsessionRequestID && state.subsessionRequestID)) {
            receiveSubsessions(event);
            return;
        }
        if (event.type === 'workspace.changes' || (event.type === 'error' && event.requestId?.startsWith('changes-'))) {
            receiveWorkspaceChanges(event);
            return;
        }
        if (event.type === 'prompts' || (event.type === 'error' && event.requestId?.startsWith('prompts-'))) {
            receivePromptHistory(event);
            return;
        }
        if (state.historyPageReading) {
            if (event.type === 'history.end' && event.historyPage) {
                finishOlderHistoryPage(event);
                return;
            }
            if (event.type === 'error' && event.requestId === state.historyRequestID) {
                cancelOlderHistoryPage();
            }
            else if (event.type === 'history.start' && !event.historyPage) {
                cancelOlderHistoryPage();
            }
            else {
                state.historyPageEvents.push(event);
                return;
            }
        }
        if (event.id)
            state.lastEventID = Math.max(state.lastEventID, event.id);
        if (event.progress && state.currentView && state.activeTurn && event.turnId === state.activeTurnID) {
            state.currentView.progress = event.progress;
            renderSessionProgress();
        }
        const recoveredCompletion = state.runtimeRecoveryActive && event.type === 'turn.completed' && event.status === 'interrupted';
        if (state.runtimeRecoveryActive && !isRuntimeRecoveryEvent(event))
            state.runtimeRecoveryActive = false;
        switch (event.type) {
            case 'history.start': {
                if (event.historyPage) {
                    if (!state.historyPageLoading || event.requestId !== state.historyRequestID)
                        return;
                    state.historyPageReading = true;
                    state.historyPageCursor = event.historyCursor || '';
                    state.historyPageEvents = [];
                    renderHistoryControl();
                    return;
                }
                const incompleteHistory = Boolean(state.currentView && !state.currentView.historyLoaded);
                const replacedJournal = Boolean(state.currentView?.journalID && state.currentView.journalID !== event.journalId);
                const replaceHistoryCursor = event.reset || replacedJournal || incompleteHistory || !state.currentView || state.lastEventID === 0;
                if (event.reset || replacedJournal || incompleteHistory) {
                    resetCurrentSessionView();
                }
                if (state.currentView && event.journalId)
                    state.currentView.journalID = event.journalId;
                if (replaceHistoryCursor)
                    state.historyCursor = event.historyCursor || '';
                state.historyLastEventID = event.lastEventId || 0;
                state.replayingHistory = true;
                break;
            }
            case 'history.end':
                if (!event.historyPage) {
                    finishHistoryReplay(event.historyState);
                    requestWorkspaceChanges(true);
                }
                break;
            case 'prompt.suggestion':
                if (!state.replayingHistory) {
                    state.promptSuggestion = event.text || '';
                    updateComposerAction();
                }
                break;
            case 'runtime.status': {
                const previousTasks = state.runtimeStatus?.backgroundTaskDetails || [];
                state.runtimeStatus = event.runtime || null;
                updateComposerAction();
                if (state.currentView)
                    state.currentView.runtimeStatus = state.runtimeStatus;
                renderRuntimeStatus();
                refreshSessionProgress();
                announceBackgroundTaskChanges(previousTasks, state.runtimeStatus?.backgroundTaskDetails || []);
                break;
            }
            case 'runtime.recovered':
                state.runtimeRecoveryActive = true;
                renderRecovery(event);
                break;
            case 'user.message.steered':
                endAssistantSegment(event.turnId);
                renderAcceptedUser(event);
                break;
            case 'user.message':
                renderUser(event);
                break;
            case 'user.message.updated':
                renderPendingUser(event);
                break;
            case 'user.message.removed':
                discardPendingMessage(event.turnId);
                if (!state.replayingHistory)
                    showToast('Pending message removed');
                break;
            case 'turn.started':
                state.promptSuggestion = '';
                endAssistantSegment(event.turnId);
                if (!state.activeTurn || state.activeTurnID !== event.turnId) {
                    const timestamp = Date.parse(event.timestamp || '');
                    state.activeTurnStartedAt = Number.isNaN(timestamp) ? (state.replayingHistory ? 0 : Date.now()) : timestamp;
                }
                if (state.currentView)
                    state.currentView.progress = event.progress;
                state.activeTurn = true;
                state.activeTurnID = event.turnId || '';
                state.waitingForInput = false;
                state.interrupting = false;
                acceptPendingMessage(event.turnId);
                updateComposerAction();
                refreshSessionProgress();
                break;
            case 'turn.interrupting':
                state.interrupting = true;
                updateComposerAction();
                refreshSessionProgress();
                break;
            case 'assistant.delta':
                renderAssistantDelta(event);
                break;
            case 'assistant.message':
                renderAssistantMessage(event);
                break;
            case 'tool.started':
                endAssistantSegment(event.turnId);
                renderTool(event);
                break;
            case 'tool.delta':
                appendToolDelta(event);
                break;
            case 'tool.completed':
                endAssistantSegment(event.turnId);
                completeTool(event);
                break;
            case 'goal.updated':
                endAssistantSegment(event.turnId);
                renderGoal(event);
                break;
            case 'input.requested':
                endAssistantSegment(event.turnId);
                state.waitingForInput = true;
                refreshSessionProgress();
                renderInputRequest(event);
                break;
            case 'input.resolved':
                state.waitingForInput = false;
                refreshSessionProgress();
                resolveInputCard(event);
                break;
            case 'file.diff':
                endAssistantSegment(event.turnId);
                renderDiff(event);
                break;
            case 'turn.completed':
                endAssistantSegment(event.turnId);
                renderTurnEnd(event, recoveredCompletion);
                if (!state.replayingHistory)
                    requestWorkspaceChanges(true);
                break;
            case 'error':
                endAssistantSegment(event.turnId);
                if (event.requestId && event.requestId === state.historyRequestID)
                    cancelOlderHistoryPage();
                renderError(event);
                break;
        }
    }
    function renderUser(event) {
        if (event.turnId) {
            renderPendingUser(event);
            return;
        }
        renderAcceptedUser(event);
    }
    let currentRequestRow = null;
    let currentRequestUpdateFrame = null;
    function hideCurrentRequest() {
        if (!currentRequestRow && elements.currentRequest.hidden)
            return;
        currentRequestRow = null;
        elements.currentRequest.hidden = true;
    }
    function updateCurrentRequest() {
        if (elements.sessionsView.hidden)
            return;
        if (elements.messages.hidden) {
            hideCurrentRequest();
            return;
        }
        const viewportTop = elements.messages.getBoundingClientRect().top;
        let request = null;
        for (const row of elements.messages.querySelectorAll('.event-row.user')) {
            const bounds = row.getBoundingClientRect();
            if (bounds.top > viewportTop)
                break;
            if (bounds.bottom > viewportTop) {
                request = null;
                break;
            }
            request = row;
        }
        const text = request?.dataset.requestText || '';
        if (!request || !text) {
            hideCurrentRequest();
            return;
        }
        if (currentRequestRow === request && !elements.currentRequest.hidden && elements.currentRequestText.textContent === text)
            return;
        currentRequestRow = request;
        elements.currentRequestText.textContent = text;
        elements.currentRequestButton.title = text;
        elements.currentRequest.hidden = false;
    }
    function scheduleCurrentRequestUpdate() {
        if (currentRequestUpdateFrame !== null)
            return;
        currentRequestUpdateFrame = window.requestAnimationFrame(() => {
            currentRequestUpdateFrame = null;
            updateCurrentRequest();
        });
    }
    function jumpToCurrentRequest() {
        const request = currentRequestRow;
        if (!request)
            return;
        pauseMessagesScroll();
        hideCurrentRequest();
        request.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
    function updateJumpToLatest() {
        elements.jumpToLatest.hidden = !state.selected || elements.sessionsView.hidden ||
            elements.messages.hidden || messagesNearBottom();
    }
    function jumpToLatest() {
        state.jumpToLatestPending = true;
        state.messagesScrollPaused = false;
        state.messagesScrollTop = elements.messages.scrollTop;
        state.pinHistoryToBottom = state.replayingHistory;
        scheduleBottomAnchor();
        elements.jumpToLatest.hidden = true;
        elements.messages.focus({ preventScroll: true });
    }
    // History omits request IDs. Match the wire format of Agora's Go XML encoder,
    // which escapes line breaks even in the message body.
    const agoraEscapes = {
        '&amp;': '&', '&lt;': '<', '&gt;': '>', '&#34;': '"', '&#39;': "'",
        '&#x9;': '\t', '&#xA;': '\n', '&#xD;': '\r',
    };
    const agoraText = String.raw `(?:[^<>&"\x00-\x1f]|${Object.keys(agoraEscapes).join('|')})`;
    // boundedHistoryText can cut through an escape such as &amp; at the gap.
    const historyTruncationMarker = '\n… history item truncated …\n';
    const agoraHistoryGap = String.raw `(?:&[#\w]{0,3})?${historyTruncationMarker}`;
    const agoraEnvelope = new RegExp(String.raw `^<agora-message from="(?<from>[a-z0-9_.-]+)"(?: from-name="(?<name>${agoraText}*)")?` +
        String.raw ` id="[\w-]+" conversation="[\w-]+" participants="[a-z0-9_.,-]+"(?: reply-to="(?<reply>[\w-]+)")?` +
        String.raw ` sequence="[1-9]\d*" created-at="\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z"` +
        String.raw ` truncated="(?<truncated>true|false)">(?<body>${agoraText}+)` +
        String.raw `(?:${agoraHistoryGap}(?<tail>${agoraText}*))?</agora-message>$`);
    function isAgoraHistoryFragment(part) {
        const [head, tail] = part.split(historyTruncationMarker);
        if (tail === undefined)
            return false;
        const opening = '<agora-message ';
        const closing = '</agora-message>';
        return (head.startsWith(opening) || opening.startsWith(head)) &&
            (tail.endsWith(closing) || closing.endsWith(tail));
    }
    function agoraMessages({ text, attachments }) {
        if (attachments?.length || !text?.startsWith('<agora-message '))
            return null;
        const decode = (value) => value.replace(/&[^;]+;/g, entity => agoraEscapes[entity]);
        const messages = [];
        // The runtime joins queued submissions with a blank line. Leave mixed prose alone.
        for (const part of text.split('\n\n')) {
            const fields = agoraEnvelope.exec(part)?.groups;
            if (!fields) {
                // A history cut through a tag must not hide the intact queued deliveries.
                if (!isAgoraHistoryFragment(part))
                    return null;
                messages.push({ fragment: part });
                continue;
            }
            messages.push({
                sender: decode(fields.name || '').trim() || fields.from,
                body: decode(fields.body),
                historyTail: fields.tail === undefined ? undefined : decode(fields.tail),
                reply: Boolean(fields.reply),
                truncated: fields.truncated === 'true' || fields.tail !== undefined,
            });
        }
        return messages.some(message => 'sender' in message) ? messages : null;
    }
    function renderAgoraMessages(parent, messages, markdown = false) {
        for (const message of messages) {
            if ('fragment' in message) {
                const details = document.createElement('details');
                details.className = 'agora-fragment';
                const summary = document.createElement('summary');
                summary.textContent = 'Truncated history fragment';
                details.append(summary, document.createTextNode(message.fragment));
                parent.append(details);
                continue;
            }
            const header = document.createElement('div');
            header.className = 'agora-header';
            const label = document.createElement('span');
            label.className = 'agora-label';
            label.textContent = 'Agora';
            const sender = document.createElement('bdi');
            sender.textContent = message.sender;
            const metadata = document.createElement('span');
            metadata.textContent = ['Unverified', message.reply && 'Reply', message.truncated && 'Truncated'].filter(Boolean).join(' · ');
            header.append(label, sender, metadata);
            const body = document.createElement('div');
            body.className = 'agora-body';
            if (markdown)
                renderMessageMarkdown(body, message.body);
            else
                body.textContent = message.body;
            parent.append(header, body);
            if (message.historyTail !== undefined) {
                // The gap can hide a queued message boundary. Keep the tail separate
                // so Markdown and sender attribution do not span the missing text.
                const gap = document.createElement('div');
                gap.className = 'agora-header';
                gap.textContent = historyTruncationMarker.trim();
                const tail = document.createElement('div');
                tail.className = 'agora-body';
                tail.textContent = message.historyTail;
                parent.append(gap, tail);
            }
        }
    }
    function renderAcceptedUser(event) {
        ensureConversation();
        const row = document.createElement('div');
        row.className = 'event-row user';
        if (state.replayingHistory)
            row.style.animation = 'none';
        if (event.id)
            row.dataset.eventId = String(event.id);
        if (event.turnId && event.type !== 'user.message.steered')
            row.dataset.turnId = event.turnId;
        const message = document.createElement('div');
        message.className = 'user-message';
        const bubble = document.createElement('div');
        bubble.className = 'message-bubble';
        const deliveries = agoraMessages(event);
        if (deliveries) {
            row.dataset.requestText = deliveries.map(delivery => 'fragment' in delivery ? 'Truncated history fragment' : 'Agora · ' + delivery.body).join('\n\n');
            bubble.classList.add('agora-message');
            renderAgoraMessages(bubble, deliveries, true);
        }
        else {
            row.dataset.requestText = event.text || (event.attachments || []).map(attachment => attachment.name).join(', ');
            renderMessageMarkdown(bubble, event.text);
        }
        appendMessageAttachments(bubble, event.attachments || []);
        message.append(bubble);
        row.append(message);
        elements.messages.append(row);
        scrollToBottom();
    }
    function renderPendingUser(event) {
        const existing = state.pendingMessage;
        if (existing) {
            if (existing.event.turnId !== event.turnId) {
                renderAcceptedUser(event);
                return;
            }
            existing.event = { ...event, revision: event.revision || 1 };
            renderPendingMessageContent(existing);
            return;
        }
        const item = document.createElement('div');
        item.className = 'pending-message-card';
        const text = document.createElement('div');
        text.className = 'pending-message-text';
        const actions = document.createElement('div');
        actions.className = 'pending-message-actions';
        item.append(text, actions);
        elements.pending.append(item);
        elements.pending.hidden = false;
        const pending = { event: { ...event, revision: event.revision || 1 }, item, text, actions };
        state.pendingMessage = pending;
        renderPendingMessageContent(pending);
    }
    function pendingMessageText(event) {
        const names = (event.attachments || []).map(attachment => attachment.name);
        return [event.text, names.length ? `Attachments: ${names.join(', ')}` : ''].filter(Boolean).join(' · ');
    }
    function renderPendingMessageContent(pending) {
        pending.item.classList.remove('editing');
        const deliveries = agoraMessages(pending.event);
        if (deliveries) {
            pending.text.replaceChildren();
            renderAgoraMessages(pending.text, deliveries);
        }
        else {
            pending.text.textContent = pendingMessageText(pending.event);
        }
        pending.actions.replaceChildren();
        const status = document.createElement('span');
        status.className = 'pending-message-status';
        status.textContent = 'Pending';
        const edit = document.createElement('button');
        edit.type = 'button';
        edit.className = 'pending-message-edit';
        edit.textContent = 'Edit';
        edit.setAttribute('aria-label', 'Edit pending message');
        edit.addEventListener('click', () => editPendingUser(pending.event.turnId));
        const remove = document.createElement('button');
        remove.type = 'button';
        remove.className = 'pending-message-remove';
        remove.textContent = 'Remove';
        remove.setAttribute('aria-label', 'Remove pending message');
        remove.addEventListener('click', () => removePendingUser(pending.event.turnId));
        pending.actions.append(status, edit, remove);
        updateComposerAction();
    }
    function removePendingUser(turnID) {
        const pending = state.pendingMessage;
        if (!pending || pending.event.turnId !== turnID)
            return;
        if (!window.confirm('Remove this pending message?'))
            return;
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
            showToast('Session is disconnected');
            return;
        }
        state.socket.send(JSON.stringify({
            type: 'message.remove',
            requestId: sessionRequestID('message-remove'),
            turnId: pending.event.turnId,
            expectedRevision: pending.event.revision,
        }));
    }
    function editPendingUser(turnID) {
        const pending = state.pendingMessage;
        if (!pending || pending.event.turnId !== turnID)
            return;
        pending.item.classList.add('editing');
        const input = document.createElement('textarea');
        input.className = 'pending-message-input';
        input.value = pending.event.text || '';
        input.setAttribute('aria-label', 'Pending message');
        pending.text.replaceChildren(input);
        const cancel = document.createElement('button');
        cancel.type = 'button';
        cancel.className = 'pending-message-edit';
        cancel.textContent = 'Cancel';
        cancel.addEventListener('click', () => renderPendingMessageContent(pending));
        const save = document.createElement('button');
        save.type = 'button';
        save.className = 'pending-message-save';
        save.textContent = 'Save';
        save.addEventListener('click', () => {
            const text = input.value.trim();
            if (!text && !(pending.event.attachments || []).length)
                return;
            if (!state.socket || state.socket.readyState !== WebSocket.OPEN) {
                showToast('Session is disconnected');
                return;
            }
            state.socket.send(JSON.stringify({
                type: 'message.edit',
                requestId: sessionRequestID('message-edit'),
                turnId: pending.event.turnId,
                text,
                expectedRevision: pending.event.revision,
            }));
            renderPendingMessageContent(pending);
        });
        pending.actions.replaceChildren(cancel, save);
        if (typeof input.focus === 'function')
            input.focus();
    }
    function attachmentURL(attachment) {
        if (!state.selected)
            return '#';
        return `/api/sessions/${encodeURIComponent(state.selected.namespace)}/${encodeURIComponent(state.selected.name)}/attachments/${encodeURIComponent(attachment.id)}`;
    }
    function appendMessageAttachments(parent, attachments) {
        if (!attachments.length)
            return;
        const list = document.createElement('div');
        list.className = 'message-attachments';
        for (const attachment of attachments) {
            const link = document.createElement('a');
            link.className = 'message-attachment';
            link.href = attachmentURL(attachment);
            link.target = '_blank';
            link.rel = 'noopener noreferrer';
            if ((attachment.mediaType || '').startsWith('image/')) {
                const preview = document.createElement('img');
                preview.src = link.href;
                preview.alt = attachment.name;
                preview.loading = 'lazy';
                preview.addEventListener('load', updateJumpToLatest);
                link.append(preview);
            }
            const label = document.createElement('span');
            label.textContent = attachment.name;
            link.append(label);
            list.append(link);
        }
        parent.append(list);
    }
    function acceptPendingMessage(turnID) {
        const pending = state.pendingMessage;
        if (!pending || pending.event.turnId !== turnID)
            return;
        pending.item.remove();
        state.pendingMessage = null;
        elements.pending.hidden = true;
        renderAcceptedUser(pending.event);
    }
    function discardPendingMessage(turnID) {
        const pending = state.pendingMessage;
        if (!pending || pending.event.turnId !== turnID)
            return;
        pending.item.remove();
        state.pendingMessage = null;
        elements.pending.hidden = true;
        updateComposerAction();
    }
    function assistantBubble(turnID) {
        const key = turnID || 'current';
        let bubble = state.assistantSegmentByTurn.get(key);
        if (bubble)
            return bubble;
        ensureConversation();
        const row = document.createElement('div');
        row.className = 'event-row assistant';
        if (state.replayingHistory)
            row.style.animation = 'none';
        const avatar = document.createElement('div');
        avatar.className = 'agent-avatar';
        avatar.textContent = providerInitials(state.selected?.provider);
        bubble = document.createElement('div');
        bubble.className = 'message-bubble';
        row.append(avatar, bubble);
        elements.messages.append(row);
        state.assistantSegmentByTurn.set(key, bubble);
        return bubble;
    }
    function endAssistantSegment(turnID) {
        const key = turnID || 'current';
        const bubble = state.assistantSegmentByTurn.get(key);
        if (bubble)
            finishAssistantMarkdown(bubble, state.assistantTextByTurn.get(key) || '');
        state.assistantSegmentByTurn.delete(key);
        state.assistantTextByTurn.delete(key);
    }
    const pendingAssistantRenders = new WeakMap();
    function renderAssistantMarkdown(bubble, text, imageBase = '') {
        const pending = pendingAssistantRenders.get(bubble);
        if (pending)
            window.cancelAnimationFrame(pending.frame);
        pendingAssistantRenders.delete(bubble);
        const pinToBottom = elements.messages.contains(bubble) &&
            (state.replayingHistory ? state.pinHistoryToBottom : messagesNearBottom());
        renderMessageMarkdown(bubble, text, imageBase);
        if (pinToBottom)
            scheduleBottomAnchor();
    }
    function finishAssistantMarkdown(bubble, text) {
        bubble.classList.remove('is-streaming');
        const session = state.selected;
        const imageBase = session
            ? `/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/workspace-image?path=`
            : '';
        renderAssistantMarkdown(bubble, text, imageBase);
    }
    function renderAssistantDelta(event) {
        const key = event.turnId || 'current';
        const bubble = assistantBubble(event.turnId);
        const delta = event.text || '';
        const text = (state.assistantTextByTurn.get(key) || '') + delta;
        state.assistantTextByTurn.set(key, text);
        bubble.classList.add('is-streaming');
        if (state.replayingHistory) {
            renderAssistantMarkdown(bubble, text);
            return;
        }
        const pending = pendingAssistantRenders.get(bubble);
        if (pending) {
            pending.text = text;
            return;
        }
        const update = { text, frame: 0 };
        update.frame = window.requestAnimationFrame(() => {
            pendingAssistantRenders.delete(bubble);
            renderAssistantMarkdown(bubble, update.text);
        });
        pendingAssistantRenders.set(bubble, update);
    }
    function renderAssistantMessage(event) {
        const key = event.turnId || 'current';
        const bubble = assistantBubble(event.turnId);
        const text = completedAssistantText(event.text, state.assistantTextByTurn.get(key));
        state.assistantTextByTurn.set(key, text);
        finishAssistantMarkdown(bubble, text);
        state.assistantSegmentByTurn.delete(key);
        state.assistantTextByTurn.delete(key);
    }
    function renderTool(event) {
        ensureConversation();
        if (event.toolId && state.tools.has(event.toolId))
            return;
        const card = document.createElement('div');
        card.className = 'tool-card';
        card.dataset.status = event.status || 'running';
        const header = document.createElement('div');
        header.className = 'tool-card-header';
        const icon = document.createElement('span');
        icon.className = 'tool-icon';
        icon.textContent = event.status === 'failed' ? '!' : event.status && event.status !== 'running' ? '✓' : '◇';
        const name = document.createElement('span');
        name.className = 'tool-name';
        name.textContent = event.toolName || 'Tool';
        const status = document.createElement('span');
        status.className = 'tool-status';
        status.textContent = event.status || 'running';
        header.append(icon, name, status);
        card.append(header);
        renderToolOutput(card, event.output);
        elements.messages.append(card);
        if (event.toolId)
            state.tools.set(event.toolId, card);
        scrollToBottom();
    }
    function appendToolDelta(event) {
        let card = state.tools.get(event.toolId);
        if (!card) {
            renderTool({ ...event, status: 'running' });
            card = state.tools.get(event.toolId);
        }
        if (!card)
            return;
        card.toolOutput = (card.toolOutput || '') + (event.output || '');
        renderToolOutput(card, card.toolOutput);
        scrollToBottom();
    }
    function toolOutputPreview(output, maxLines = 5) {
        const text = String(output || '').replace(/\r\n?/g, '\n').replace(/\n+$/, '');
        if (!text)
            return { text: '', fullText: '', totalLines: 0, omittedLines: 0 };
        const lines = text.split('\n');
        if (lines.length <= maxLines) {
            return { text, fullText: text, totalLines: lines.length, omittedLines: 0 };
        }
        const head = Math.floor((maxLines - 1) / 2);
        const tail = maxLines - 1 - head;
        const omittedLines = lines.length - head - tail;
        const preview = [
            ...lines.slice(0, head),
            `… +${omittedLines} lines`,
            ...lines.slice(lines.length - tail),
        ];
        return { text: preview.join('\n'), fullText: text, totalLines: lines.length, omittedLines };
    }
    function renderToolOutput(card, output) {
        const preview = toolOutputPreview(output);
        if (!preview.text)
            return;
        let container = card.querySelector('.tool-output');
        if (!container) {
            container = document.createElement('div');
            container.className = 'tool-output';
            card.append(container);
        }
        container.replaceChildren();
        if (preview.omittedLines) {
            const details = document.createElement('details');
            details.className = 'tool-output-details';
            const summary = document.createElement('summary');
            summary.className = 'tool-output-summary';
            summary.textContent = `Show all ${preview.totalLines} lines`;
            const full = document.createElement('pre');
            full.className = 'tool-output-full';
            full.textContent = preview.fullText;
            details.append(summary, full);
            container.append(details);
        }
        const visible = document.createElement('pre');
        visible.className = 'tool-output-preview';
        visible.textContent = preview.text;
        container.append(visible);
    }
    function completeTool(event) {
        const card = state.tools.get(event.toolId);
        if (!card) {
            renderTool({ ...event, status: event.status || 'completed' });
            return;
        }
        card.dataset.status = event.status || 'completed';
        card.querySelector('.tool-status').textContent = event.status || 'completed';
        card.querySelector('.tool-icon').textContent = event.status === 'failed' ? '!' : '✓';
        card.toolOutput = event.output || card.toolOutput || '';
        renderToolOutput(card, card.toolOutput);
        scrollToBottom();
    }
    function renderGoal(event) {
        ensureConversation();
        const card = document.createElement('div');
        card.className = 'goal-card';
        if (!event.goal) {
            card.textContent = event.status === 'cleared' ? 'Goal cleared.' : 'No goal is currently set.';
        }
        else {
            const goal = event.goal;
            let usage = '';
            if (goal.tokenBudget != null)
                usage = ` · ${goal.tokensUsed || 0}/${goal.tokenBudget} tokens`;
            else if (goal.tokensUsed)
                usage = ` · ${goal.tokensUsed} tokens`;
            const status = document.createElement('strong');
            status.textContent = `Goal ${goal.status}${usage}`;
            const objective = document.createElement('div');
            objective.textContent = goal.objective || '';
            card.append(status, objective);
        }
        elements.messages.append(card);
        scrollToBottom();
    }
    function bindOtherAnswer(controls, other, multiSelect) {
        if (multiSelect)
            return;
        for (const control of controls) {
            control.addEventListener('change', () => {
                if (control.checked)
                    other.value = '';
            });
        }
        other.addEventListener('input', () => {
            if (!other.value.trim())
                return;
            controls.forEach(control => { control.checked = false; });
        });
    }
    function renderInputRequest(event) {
        ensureConversation();
        if (!event.inputId || state.inputs.has(event.inputId))
            return;
        const card = document.createElement('form');
        card.className = 'input-card';
        const eyebrow = document.createElement('div');
        eyebrow.className = 'input-eyebrow';
        eyebrow.textContent = 'Input requested';
        card.append(eyebrow);
        const rows = [];
        for (const question of event.questions || []) {
            const fieldset = document.createElement('fieldset');
            const legend = document.createElement('legend');
            legend.textContent = question.header || 'Question';
            const prompt = document.createElement('div');
            prompt.className = 'input-question';
            prompt.textContent = question.question;
            const choices = document.createElement('div');
            choices.className = 'input-options';
            const controls = [];
            for (const option of question.options || []) {
                const choice = document.createElement('label');
                choice.className = 'input-option';
                const control = document.createElement('input');
                control.type = question.multiSelect ? 'checkbox' : 'radio';
                control.name = `${event.inputId}-${question.id}`;
                control.value = option.label;
                const copy = document.createElement('span');
                const label = document.createElement('strong');
                label.textContent = option.label;
                const description = document.createElement('small');
                description.textContent = option.description || '';
                copy.append(label, description);
                choice.append(control, copy);
                choices.append(choice);
                controls.push(control);
            }
            const other = document.createElement('input');
            other.className = 'input-other';
            other.type = question.secret ? 'password' : 'text';
            other.placeholder = question.options?.length ? 'Or type another answer' : 'Type your answer';
            other.autocomplete = 'off';
            bindOtherAnswer(controls, other, question.multiSelect);
            fieldset.append(legend, prompt, choices, other);
            card.append(fieldset);
            rows.push({ question, controls, other });
        }
        const actions = document.createElement('div');
        actions.className = 'input-actions';
        const cancel = document.createElement('button');
        cancel.type = 'button';
        cancel.textContent = 'Cancel';
        cancel.addEventListener('click', () => sendInputResponse(event.inputId, null, true));
        const submit = document.createElement('button');
        submit.type = 'submit';
        submit.textContent = 'Send answers';
        actions.append(cancel, submit);
        card.append(actions);
        card.addEventListener('submit', submitEvent => {
            submitEvent.preventDefault();
            const answers = {};
            for (const row of rows) {
                let values = row.controls.filter(control => control.checked).map(control => control.value);
                const other = row.other.value.trim();
                if (other)
                    values = row.question.multiSelect ? [...values, other] : [other];
                if (!values.length) {
                    showToast(`Answer “${row.question.question}” before continuing.`);
                    row.other.focus();
                    return;
                }
                answers[row.question.id] = values;
            }
            sendInputResponse(event.inputId, answers, false);
        });
        elements.messages.append(card);
        state.inputs.set(event.inputId, card);
        scrollToBottom();
    }
    function sendInputResponse(inputId, answers, cancel) {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN)
            return;
        state.socket.send(JSON.stringify({ type: 'input', inputId, ...(answers ? { answers } : {}), ...(cancel ? { cancel: true } : {}) }));
    }
    function resolveInputCard(event) {
        const card = state.inputs.get(event.inputId);
        if (!card)
            return;
        card.querySelector('.input-eyebrow').textContent = `Input ${event.status || 'resolved'}`;
        card.querySelectorAll('button, input').forEach(control => { control.disabled = true; });
    }
    function renderDiff(event) {
        if (!event.diff)
            return;
        const files = parseFileDiffs(event.diff);
        const key = event.turnId || `diff-${event.id || 'current'}`;
        let block = state.diffs.get(key);
        const created = !block;
        if (!block) {
            ensureConversation();
            const card = document.createElement('section');
            card.className = 'diff-card';
            card.setAttribute('aria-label', 'File changes');
            const header = document.createElement('div');
            header.className = 'diff-card-header';
            const title = document.createElement('strong');
            title.textContent = 'File changes';
            const count = document.createElement('span');
            const list = document.createElement('div');
            list.className = 'changes-list';
            header.append(title, count);
            card.append(header, list);
            elements.messages.append(card);
            block = { count, list, files: new Map() };
            state.diffs.set(key, block);
        }
        for (const file of files)
            block.files.set(file.name, file.diff);
        if (state.replayingHistory) {
            block.dirty = true;
            block.openFirst = block.openFirst || created;
        }
        else {
            renderDiffBlock(block, created);
            if (created)
                scrollToBottom();
        }
    }
    function changesBranchLabel(ref) {
        return ref.replace(/^refs\/(heads|remotes)\//, '');
    }
    function renderChangesControls() {
        elements.changesScope.value = state.changesScope;
        elements.changesBaseLabel.hidden = state.changesScope !== 'branch';
        const branches = state.workspaceChanges?.branches || [];
        const refs = state.changesBaseRef && !branches.includes(state.changesBaseRef)
            ? [...branches, state.changesBaseRef] : branches;
        const key = JSON.stringify(refs);
        if (elements.changesBase.dataset.branches !== key) {
            elements.changesBase.dataset.branches = key;
            const placeholder = document.createElement('option');
            placeholder.value = '';
            placeholder.textContent = 'Select base branch';
            const options = refs.map(ref => {
                const option = document.createElement('option');
                option.value = ref;
                option.textContent = changesBranchLabel(ref);
                return option;
            });
            elements.changesBase.replaceChildren(placeholder, ...options);
        }
        elements.changesBase.value = state.changesBaseRef;
    }
    function changeChangesComparison() {
        state.changesScope = elements.changesScope.value;
        state.changesBaseRef = elements.changesBase.value;
        state.changesRequestID = '';
        state.changesRefreshPending = false;
        state.workspaceChanges = {
            files: [], branches: state.workspaceChanges?.branches, branchesTruncated: state.workspaceChanges?.branchesTruncated,
            message: 'Loading workspace changes…',
        };
        state.fileChanges = new Map();
        renderFileChanges();
        requestWorkspaceChanges();
    }
    function requestWorkspaceChanges(refreshPending = false) {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN)
            return;
        if (state.changesRequestID) {
            state.changesRefreshPending ||= refreshPending;
            return;
        }
        state.changesRequestID = sessionRequestID('changes');
        state.socket.send(JSON.stringify({
            type: 'workspace.changes', requestId: state.changesRequestID,
            scope: state.changesScope, baseRef: state.changesScope === 'branch' ? state.changesBaseRef : undefined,
        }));
    }
    function receiveWorkspaceChanges(event) {
        if (!state.changesRequestID || event.requestId !== state.changesRequestID)
            return;
        state.changesRequestID = '';
        const previous = state.workspaceChanges;
        const received = event.changes || { files: [], message: event.text || 'Workspace changes are unavailable' };
        const snapshot = state.changesScope === 'branch' && received.scope !== 'branch'
            ? { files: [], branches: received.branches, message: 'Branch changes require an updated Session runtime' }
            : received;
        const unchanged = previous && previous.base === snapshot.base && previous.message === snapshot.message
            && previous.scope === snapshot.scope && previous.baseRef === snapshot.baseRef
            && JSON.stringify(previous.branches) === JSON.stringify(snapshot.branches)
            && previous.branchesTruncated === snapshot.branchesTruncated
            && previous.truncated === snapshot.truncated && previous.files.length === snapshot.files.length
            && previous.files.every((file, index) => file.name === snapshot.files[index].name && file.diff === snapshot.files[index].diff);
        if (!unchanged) {
            state.workspaceChanges = snapshot;
            state.fileChanges = new Map(state.workspaceChanges.files.map(file => [file.name, file.diff]));
            renderFileChanges();
        }
        if (state.changesRefreshPending) {
            state.changesRefreshPending = false;
            requestWorkspaceChanges();
        }
    }
    function parseFileDiffs(diff) {
        const lines = diff.split('\n');
        const starts = [];
        lines.forEach((line, index) => {
            if (line.startsWith('diff --git ') || /^\*\*\* (?:Add|Delete|Update) File: /.test(line))
                starts.push(index);
        });
        if (!starts.length)
            starts.push(0);
        return starts.map((start, index) => {
            const segment = lines.slice(start, starts[index + 1] ?? lines.length);
            return { name: diffFileName(segment) || 'File changes', diff: segment.join('\n') };
        });
    }
    function diffFileName(lines) {
        const patchHeader = lines.find(line => /^\*\*\* (?:Add|Delete|Update) File: /.test(line));
        if (patchHeader)
            return patchHeader.replace(/^\*\*\* (?:Add|Delete|Update) File: /, '');
        for (const prefix of ['+++ ', '--- ']) {
            const header = lines.find(line => line.startsWith(prefix));
            if (!header)
                continue;
            const path = normalizeDiffPath(header.slice(prefix.length));
            if (path !== '/dev/null')
                return path;
        }
        const header = lines.find(line => line.startsWith('diff --git '));
        if (!header)
            return '';
        const quotedPath = header.match(/ ("(?:\\.|[^"\\])*")$/)?.[1];
        if (quotedPath)
            return normalizeDiffPath(quotedPath);
        const separator = header.lastIndexOf(' b/');
        return normalizeDiffPath(separator < 0 ? header.slice('diff --git '.length) : header.slice(separator + 1));
    }
    function normalizeDiffPath(value) {
        const rawPath = value.split('\t', 1)[0];
        const path = rawPath.startsWith('"') && rawPath.endsWith('"')
            ? decodeGitQuotedPath(rawPath.slice(1, -1))
            : rawPath;
        return path.replace(/^[ab]\//, '');
    }
    function decodeGitQuotedPath(value) {
        const bytes = [];
        const encoder = new TextEncoder();
        const escapedBytes = { a: 7, b: 8, t: 9, n: 10, v: 11, f: 12, r: 13, '\\': 92, '"': 34 };
        const append = text => bytes.push(...encoder.encode(text));
        for (let index = 0; index < value.length;) {
            if (value[index] !== '\\') {
                const character = String.fromCodePoint(value.codePointAt(index));
                append(character);
                index += character.length;
                continue;
            }
            index++;
            if (index === value.length) {
                append('\\');
                break;
            }
            const octal = value.slice(index).match(/^[0-7]{1,3}/)?.[0];
            if (octal) {
                bytes.push(Number.parseInt(octal, 8));
                index += octal.length;
                continue;
            }
            const escaped = value[index];
            if (Object.prototype.hasOwnProperty.call(escapedBytes, escaped))
                bytes.push(escapedBytes[escaped]);
            else
                append(escaped);
            index++;
        }
        return new TextDecoder().decode(new Uint8Array(bytes));
    }
    function renderFileChanges() {
        const openFiles = new Set([...elements.changesList.querySelectorAll('.file-change[open]')].map(item => item.dataset.path));
        const count = state.fileChanges.size;
        updateFileChangesHeader();
        if (!count) {
            elements.changesList.replaceChildren();
            const empty = document.createElement('div');
            empty.className = 'changes-empty';
            empty.textContent = !state.selected ? 'Choose a Session to inspect its file changes.'
                : state.workspaceChanges?.message || (state.workspaceChanges
                    ? (state.changesScope === 'branch' ? 'No committed branch changes.' : 'No uncommitted changes.')
                    : 'Loading workspace changes…');
            elements.changesList.append(empty);
            return;
        }
        renderFileChangeList(elements.changesList, state.fileChanges, openFiles);
    }
    function renderDiffBlock(block, created) {
        const openFiles = new Set([...block.list.querySelectorAll('.file-change[open]')].map(item => item.dataset.path));
        if (created && block.files.size === 1)
            openFiles.add(block.files.keys().next().value);
        const count = block.files.size;
        block.count.textContent = count === 1 ? '1 file' : `${count} files`;
        renderFileChangeList(block.list, block.files, openFiles);
    }
    function renderFileChangeList(list, files, openFiles) {
        list.replaceChildren();
        for (const [path, diff] of files) {
            const details = document.createElement('details');
            details.className = 'file-change';
            details.dataset.path = path;
            details.open = openFiles.has(path);
            const summary = document.createElement('summary');
            const name = document.createElement('span');
            name.className = 'file-change-name';
            name.textContent = path;
            const stats = diffStats(diff);
            const stat = document.createElement('span');
            stat.className = 'file-change-stat';
            stat.setAttribute('aria-label', `${stats.added} additions and ${stats.removed} deletions`);
            const added = document.createElement('span');
            added.className = 'file-change-added';
            added.textContent = `+${stats.added}`;
            const removed = document.createElement('span');
            removed.className = 'file-change-removed';
            removed.textContent = `−${stats.removed}`;
            stat.append(added, removed);
            summary.append(name, stat);
            details.append(summary, renderDiffLines(diff));
            list.append(details);
        }
    }
    function diffStats(diff) {
        let added = 0;
        let removed = 0;
        for (const line of diff.split('\n')) {
            const kind = diffChangeKind(line);
            if (kind === 'added')
                added++;
            if (kind === 'removed')
                removed++;
        }
        return { added, removed };
    }
    function diffChangeKind(line) {
        if (line.startsWith('+') && !line.startsWith('+++ '))
            return 'added';
        if (line.startsWith('-') && !line.startsWith('--- '))
            return 'removed';
        return '';
    }
    function renderDiffLines(diff) {
        const lines = document.createElement('div');
        lines.className = 'diff-lines';
        for (const text of diff.split('\n')) {
            const line = document.createElement('div');
            line.className = 'diff-line';
            const kind = diffChangeKind(text);
            if (kind)
                line.classList.add(kind);
            if (text.startsWith('@@'))
                line.classList.add('hunk');
            if (/^(diff --git |index |--- |\+\+\+ )/.test(text))
                line.classList.add('metadata');
            line.textContent = text || ' ';
            lines.append(line);
        }
        return lines;
    }
    function setActiveView(view) {
        elements.viewChoice.value = view;
        elements.viewPicker.dataset.view = view;
        const conversationActive = view === 'conversation';
        const changesActive = view === 'changes';
        if (changesActive)
            requestWorkspaceChanges();
        const terminalActive = view === 'terminal';
        elements.messages.hidden = !conversationActive;
        elements.composerWrap.hidden = !conversationActive;
        elements.changes.hidden = !changesActive;
        elements.terminalView.hidden = !terminalActive;
        for (const [tab, active] of [[elements.conversationTab, conversationActive],
            [elements.changesTab, changesActive], [elements.terminalTab, terminalActive]]) {
            tab.setAttribute('aria-selected', String(active));
            tab.tabIndex = active ? 0 : -1;
        }
        if (conversationActive) {
            resizeComposer();
            updateCurrentRequest();
        }
        else
            hideCurrentRequest();
        updateJumpToLatest();
        if (terminalActive)
            sessionTerminal.show(state.selected, consoleLoginLocation);
        scheduleCompletionRead();
    }
    function handleViewTabKeydown(event) {
        const tabs = [elements.conversationTab, elements.changesTab, elements.terminalTab].filter(tab => !tab.disabled);
        const current = tabs.indexOf(event.target);
        if (current < 0)
            return;
        let target;
        if (event.key === 'ArrowLeft')
            target = tabs[(current - 1 + tabs.length) % tabs.length];
        if (event.key === 'ArrowRight')
            target = tabs[(current + 1) % tabs.length];
        if (event.key === 'Home')
            target = tabs[0];
        if (event.key === 'End')
            target = tabs[tabs.length - 1];
        if (!target)
            return;
        event.preventDefault();
        target.click();
        target.focus();
    }
    function renderError(event) {
        if (event.status === 'rejected') {
            state.interrupting = false;
            updateComposerAction();
            refreshSessionProgress();
        }
        ensureConversation();
        const card = document.createElement('div');
        card.className = 'error-card';
        card.textContent = event.text || 'The Session runtime reported an error.';
        elements.messages.append(card);
        scrollToBottom();
    }
    function renderRecovery(event) {
        ensureConversation();
        const card = document.createElement('div');
        card.className = 'recovery-card';
        card.textContent = event.text || 'Session runtime recovered';
        elements.messages.append(card);
        scrollToBottom();
    }
    function formatTurnFinishTime(date, now = new Date(Date.now())) {
        const time = new Intl.DateTimeFormat(undefined, { timeStyle: 'short' }).format(date);
        if (date.toDateString() === now.toDateString())
            return `at ${time}`;
        const day = new Intl.DateTimeFormat(undefined, {
            month: 'short', day: 'numeric',
            ...(date.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' }),
        }).format(date);
        return `${day} at ${time}`;
    }
    function renderTurnEnd(event, recoveredCompletion = false) {
        const completedAt = Date.parse(event.timestamp || '');
        const matchingTurn = !event.turnId || !state.activeTurnID || event.turnId === state.activeTurnID;
        const completedTimeKnown = !Number.isNaN(completedAt) || !state.replayingHistory;
        const elapsed = state.activeTurnStartedAt > 0 && matchingTurn && completedTimeKnown && !recoveredCompletion
            ? Math.max(0, (Number.isNaN(completedAt) ? Date.now() : completedAt) - state.activeTurnStartedAt)
            : null;
        if (state.currentView)
            state.currentView.progress = undefined;
        state.activeTurn = false;
        state.activeTurnID = '';
        state.activeTurnStartedAt = 0;
        state.waitingForInput = false;
        state.interrupting = false;
        acceptPendingMessage(event.turnId);
        updateComposerAction();
        refreshSessionProgress();
        if (event.status === 'interrupted' && !state.replayingHistory)
            showToast('Active work interrupted');
        const divider = document.createElement('div');
        divider.className = 'turn-divider';
        if (event.notificationId)
            divider.dataset.notificationId = event.notificationId;
        const label = document.createElement('span');
        label.className = 'turn-divider-label';
        if (!Number.isNaN(completedAt) && !recoveredCompletion) {
            const date = new Date(completedAt);
            const status = event.status === 'failed' ? 'Failed' : event.status === 'interrupted' ? 'Interrupted' : 'Finished';
            const exact = `${status} ${new Intl.DateTimeFormat(undefined, { dateStyle: 'full', timeStyle: 'long' }).format(date)}`;
            const details = document.createElement('details');
            details.className = 'turn-timestamp';
            const summary = document.createElement('summary');
            summary.setAttribute('aria-label', exact);
            const timestamp = document.createElement('time');
            timestamp.dateTime = date.toISOString();
            timestamp.textContent = `${status} ${formatTurnFinishTime(date)}`;
            summary.append(timestamp);
            const full = document.createElement('span');
            full.className = 'turn-timestamp-detail';
            full.textContent = exact;
            details.append(summary, full);
            details.addEventListener('keydown', event => {
                if (event.key !== 'Escape')
                    return;
                details.open = false;
                details.dataset.dismissed = 'true';
            });
            details.addEventListener('pointerleave', () => { delete details.dataset.dismissed; });
            details.addEventListener('focusout', () => { delete details.dataset.dismissed; });
            label.append(details);
        }
        if (elapsed !== null) {
            if (label.hasChildNodes())
                label.append(document.createTextNode(' · '));
            const duration = document.createElement('span');
            duration.className = 'turn-duration';
            duration.textContent = `Worked for ${formatSessionProgressElapsed(elapsed)}`;
            label.append(duration);
        }
        if (label.hasChildNodes())
            divider.append(label);
        elements.messages.append(divider);
        scrollToBottom();
        scheduleCompletionRead();
    }
    function isRuntimeRecoveryEvent(event) {
        return event.type === 'runtime.recovered'
            || (event.type === 'input.resolved' && event.status === 'cancelled')
            || (event.type === 'turn.completed' && event.status === 'interrupted');
    }
    function scrollToBottom() {
        if (state.replayingHistory) {
            if (state.pinHistoryToBottom)
                scheduleBottomAnchor();
            return;
        }
        if (messagesNearBottom())
            scheduleBottomAnchor();
        updateJumpToLatest();
    }
    function messagesBottomDistance() {
        return elements.messages.scrollHeight - elements.messages.scrollTop - elements.messages.clientHeight;
    }
    function messagesNearBottom() {
        if (state.messagesScrollPaused)
            return false;
        const distance = messagesBottomDistance();
        // Layout can clamp the viewport when a streaming segment shrinks.
        if (distance <= 1)
            state.messagesScrollTop = elements.messages.scrollTop;
        return distance < 240;
    }
    function pauseMessagesScroll() {
        state.jumpToLatestPending = false;
        state.messagesScrollPaused = true;
        state.pinHistoryToBottom = false;
        if (state.bottomScrollFrame !== null) {
            window.cancelAnimationFrame(state.bottomScrollFrame);
            state.bottomScrollFrame = null;
        }
    }
    function handleMessagesScroll() {
        if (state.jumpToLatestPending)
            return;
        const top = Math.max(0, elements.messages.scrollTop);
        if (messagesBottomDistance() <= 1) {
            state.messagesScrollPaused = false;
            state.pinHistoryToBottom = state.replayingHistory;
        }
        else if (top < state.messagesScrollTop) {
            pauseMessagesScroll();
        }
        state.messagesScrollTop = top;
        updateJumpToLatest();
    }
    function scheduleBottomAnchor() {
        if (state.bottomScrollFrame !== null)
            return;
        state.bottomScrollFrame = window.requestAnimationFrame(() => {
            state.bottomScrollFrame = null;
            if (state.jumpToLatestPending) {
                state.jumpToLatestPending = false;
            }
            else if (elements.messages.scrollTop < state.messagesScrollTop) {
                // Scrolling can move the viewport before its scroll event is delivered.
                handleMessagesScroll();
            }
            if (state.messagesScrollPaused)
                return;
            const scrollBehavior = elements.messages.style.scrollBehavior;
            elements.messages.style.scrollBehavior = 'auto';
            elements.messages.scrollTop = elements.messages.scrollHeight;
            state.messagesScrollTop = elements.messages.scrollTop;
            elements.messages.style.scrollBehavior = scrollBehavior;
            updateJumpToLatest();
        });
    }
    function currentAttachmentFiles() {
        if (!state.selected)
            return [];
        return state.attachmentDrafts.get(conversationDraftKey(state.selected)) || [];
    }
    function renderPendingAttachments() {
        const files = currentAttachmentFiles();
        elements.pendingAttachments.replaceChildren();
        elements.pendingAttachments.hidden = files.length === 0;
        files.forEach((file, index) => {
            const item = document.createElement('span');
            item.className = 'pending-attachment';
            item.textContent = file.name;
            const remove = document.createElement('button');
            remove.type = 'button';
            remove.setAttribute('aria-label', `Remove ${file.name}`);
            remove.textContent = '×';
            remove.addEventListener('click', () => {
                const remaining = currentAttachmentFiles().filter((_, fileIndex) => fileIndex !== index);
                state.attachmentDrafts.set(conversationDraftKey(state.selected), remaining);
                renderPendingAttachments();
                updateComposerAction();
            });
            item.append(remove);
            elements.pendingAttachments.append(item);
        });
    }
    function stageAttachments(fileList) {
        if (!state.selected || elements.input.disabled)
            return;
        const incoming = Array.from(fileList || []);
        const existing = currentAttachmentFiles();
        const accepted = [];
        for (const file of incoming) {
            if (file.size > 100 * 1024 * 1024) {
                showToast(`${file.name} exceeds the 100 MiB attachment limit`);
                continue;
            }
            if (existing.length + accepted.length >= 8) {
                showToast('A message supports at most 8 attachments');
                break;
            }
            accepted.push(file);
        }
        if (accepted.length)
            state.attachmentDrafts.set(conversationDraftKey(state.selected), [...existing, ...accepted]);
        renderPendingAttachments();
        updateComposerAction();
    }
    async function uploadAttachment(session, file) {
        const body = new FormData();
        body.append('file', file, file.name);
        const response = await fetch(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/attachments`, {
            method: 'POST',
            body,
        });
        if (response.status === 401) {
            window.location.replace(consoleLoginLocation());
            throw new Error('Authentication required');
        }
        if (!response.ok) {
            const payload = await response.json().catch(() => ({}));
            throw new Error(payload.error || `${response.status} ${response.statusText}`);
        }
        return response.json();
    }
    async function submitComposer(immediate = false) {
        if (state.sendingMessage)
            return;
        const text = elements.input.value.trim();
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN)
            return;
        if (composerInterruptAction()) {
            interruptActiveTurn();
            return;
        }
        if (composerCommand().invalid)
            return;
        const session = state.selected;
        const files = [...currentAttachmentFiles()];
        if (!session)
            return;
        const conversation = conversationViewKey(session);
        if (!text && files.length === 0)
            return;
        state.sendingMessage = true;
        updateComposerAction();
        elements.attachFiles.disabled = true;
        try {
            const attachments = await Promise.all(files.map(file => uploadAttachment(session, file)));
            if (!state.selected || conversationViewKey(state.selected) !== conversation || !state.socket || state.socket.readyState !== WebSocket.OPEN) {
                throw new Error('Session disconnected before the message could be sent');
            }
            state.socket.send(JSON.stringify({ type: 'message', text, immediate: immediate || undefined, attachmentIds: attachments.map(attachment => attachment.id) }));
            clearPromptDraft(session);
            state.promptSuggestion = '';
            state.attachmentDrafts.delete(conversationDraftKey(session));
            renderPendingAttachments();
        }
        catch (error) {
            showToast(errorMessage(error));
        }
        finally {
            state.sendingMessage = false;
            updateComposerAction();
            elements.attachFiles.disabled = elements.input.disabled;
        }
    }
    elements.composer.addEventListener('submit', event => {
        event.preventDefault();
        void submitComposer();
    });
    elements.attachFiles.addEventListener('click', () => elements.attachmentInput.click());
    elements.promptsButton.addEventListener('click', openPromptHistory);
    elements.promptsMore.addEventListener('click', requestPromptHistory);
    elements.promptsClose.addEventListener('click', closePromptHistory);
    elements.promptsDialog.addEventListener('cancel', closePromptHistory);
    elements.attachmentInput.addEventListener('change', () => {
        stageAttachments(elements.attachmentInput.files);
        elements.attachmentInput.value = '';
    });
    for (const eventName of ['dragenter', 'dragover']) {
        elements.composerWrap.addEventListener(eventName, event => {
            const dragEvent = event;
            if (!dragEvent.dataTransfer?.types?.includes('Files'))
                return;
            event.preventDefault();
            elements.composerWrap.classList.add('attachment-drop-target');
            dragEvent.dataTransfer.dropEffect = 'copy';
        });
    }
    for (const eventName of ['dragleave', 'drop']) {
        elements.composerWrap.addEventListener(eventName, event => {
            const dragEvent = event;
            elements.composerWrap.classList.remove('attachment-drop-target');
            if (eventName === 'drop' && dragEvent.dataTransfer?.files?.length) {
                event.preventDefault();
                stageAttachments(dragEvent.dataTransfer.files);
            }
        });
    }
    elements.useSuggestion.addEventListener('click', acceptPromptSuggestion);
    elements.input.addEventListener('keydown', event => {
        if (!elements.useSuggestion.hidden && !event.isComposing && !event.shiftKey && !event.ctrlKey && !event.altKey && !event.metaKey && (event.key === 'Tab' || event.key === 'ArrowRight')) {
            event.preventDefault();
            acceptPromptSuggestion();
            return;
        }
        if (event.key === 'Enter' && !event.shiftKey && !event.isComposing && (event.ctrlKey || !usesTouchComposer())) {
            event.preventDefault();
            if (event.ctrlKey)
                void submitComposer(true);
            else
                elements.composer.requestSubmit();
        }
    });
    elements.input.addEventListener('input', () => {
        savePromptDraft(state.selected);
        resizeComposer();
        updateComposerAction();
    });
    elements.input.addEventListener('scroll', syncComposerHighlight);
    function resizeComposer() {
        if (elements.composerWrap.hidden || elements.sessionsView.hidden)
            return;
        elements.input.style.height = 'auto';
        elements.input.style.height = `${Math.min(elements.input.scrollHeight, 160)}px`;
        syncComposerHighlight();
    }
    async function openDialog() {
        try {
            await configReady;
        }
        catch (error) {
            showToast(errorMessage(error));
            return;
        }
        if (!state.namespace)
            return;
        setConsoleView('sessions');
        elements.dialogError.textContent = '';
        setCreationMode(state.creationMode);
        elements.dialog.showModal();
        loadOptions().catch(error => { elements.dialogError.textContent = errorMessage(error); });
        if (state.creationMode === 'spawner') {
            await loadSessionSpawnerOptions();
            if (elements.dialog.open && state.creationMode === 'spawner')
                elements.sessionSpawner.focus();
        }
        else {
            window.setTimeout(() => (state.creationMode === 'yaml' ? elements.yaml : elements.form.elements.name).focus(), 0);
        }
    }
    elements.newSessionButton.addEventListener('click', openDialog);
    elements.welcomeNew.addEventListener('click', openDialog);
    document.querySelectorAll('.close-dialog').forEach(button => button.addEventListener('click', () => elements.dialog.close()));
    elements.namespaceForm.addEventListener('submit', event => event.preventDefault());
    elements.activeNamespace.addEventListener('change', () => {
        void switchNamespace(elements.activeNamespace.value).catch(error => showToast(errorMessage(error)));
    });
    for (const event of ['focus', 'pointerdown']) {
        elements.activeNamespace.addEventListener(event, () => {
            void refreshNamespaces().catch(error => showToast(errorMessage(error)));
        });
    }
    elements.activeNamespace.addEventListener('keydown', event => {
        const key = event;
        if ([' ', 'Enter', 'F4'].includes(key.key) || key.altKey && ['ArrowDown', 'ArrowUp'].includes(key.key)) {
            void refreshNamespaces().catch(error => showToast(errorMessage(error)));
        }
    });
    elements.sessionSource.addEventListener('change', () => loadSessionSource(elements.sessionSource.value));
    elements.credentialType.addEventListener('change', () => {
        const option = elements.credentialSecret.selectedOptions[0];
        if (option?.dataset.type && option.dataset.type !== elements.credentialType.value) {
            elements.credentialSecretCustom.value = option.dataset.name || '';
            elements.credentialSecret.value = customOption;
        }
        updateCredentialField();
    });
    elements.provider.addEventListener('change', renderCredentialOptions);
    elements.credentialSecret.addEventListener('change', () => {
        const option = elements.credentialSecret.selectedOptions[0];
        if (option?.dataset.type)
            elements.credentialType.value = option.dataset.type;
        updateCredentialField();
    });
    elements.workspace.addEventListener('change', updateWorkspaceField);
    elements.sectionSelect.addEventListener('change', () => {
        updateCustomSectionField(elements.sectionSelect, elements.sectionCustom);
        if (!elements.sectionCustom.hidden)
            elements.sectionCustom.focus();
    });
    elements.sectionCustom.addEventListener('input', () => {
        validateCustomSectionField(elements.sectionSelect, elements.sectionCustom);
    });
    elements.agentConfig.addEventListener('change', () => {
        elements.addAgentConfig.disabled = !elements.agentConfig.value;
    });
    elements.addAgentConfig.addEventListener('click', () => {
        const name = elements.agentConfig.value;
        if (!name || state.selectedAgentConfigs.includes(name))
            return;
        state.selectedAgentConfigs.push(name);
        renderAgentConfigOptions();
    });
    elements.formMode.addEventListener('click', () => setCreationMode('form'));
    elements.yamlMode.addEventListener('click', () => setCreationMode('yaml'));
    elements.spawnerMode.addEventListener('click', () => {
        setCreationMode('spawner');
        void loadSessionSpawnerOptions();
    });
    elements.persistentVolume.addEventListener('change', updateVolumeClaimFields);
    renderSessionSourceOptions();
    renderSectionOptions();
    renderCredentialOptions();
    renderWorkspaceOptions();
    renderAgentConfigOptions();
    updateVolumeClaimFields();
    setCreationMode('form');
    function formValue(values, name) {
        const value = values.get(name);
        return typeof value === 'string' ? value : '';
    }
    elements.form.addEventListener('submit', async (event) => {
        event.preventDefault();
        if (state.sourceLoading || state.creatingSession)
            return;
        validateCustomSectionField(elements.sectionSelect, elements.sectionCustom);
        if (!elements.form.reportValidity())
            return;
        elements.dialogError.textContent = '';
        setCreatingSession(true);
        try {
            let created;
            if (state.creationMode === 'spawner') {
                created = await api(`/api/resources/sessionspawners/${encodeURIComponent(state.namespace)}/${encodeURIComponent(elements.sessionSpawner.value)}/run`, {
                    method: 'POST',
                    body: JSON.stringify({ name: elements.sessionSpawnerName.value.trim(), values: elements.sessionSpawnerValues.value }),
                });
            }
            else if (state.creationMode === 'yaml') {
                created = await api(`/api/sessions/apply?namespace=${encodeURIComponent(state.namespace)}`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/yaml' },
                    body: elements.yaml.value,
                });
            }
            else {
                const values = new FormData(elements.form);
                const credentialType = formValue(values, 'credentialType');
                const worker = {
                    type: formValue(values, 'provider'),
                    credentials: { type: credentialType },
                };
                if (credentialType !== 'none')
                    worker.credentials.secretRef = { name: selectedCredentialName() };
                const workspace = selectedWorkspaceName();
                if (workspace)
                    worker.workspaceRef = { name: workspace };
                const model = formValue(values, 'model').trim();
                if (model)
                    worker.model = model;
                if (state.selectedAgentConfigs.length) {
                    worker.agentConfigRefs = state.selectedAgentConfigs.map(name => ({ name }));
                }
                const payload = {
                    name: formValue(values, 'name').trim(),
                    namespace: formValue(values, 'namespace').trim(),
                    worker,
                };
                Object.assign(payload, selectedSectionPayload(elements.sectionSelect, elements.sectionCustom));
                const initialBranch = formValue(values, 'initialBranch').trim();
                if (initialBranch)
                    payload.initialBranch = initialBranch;
                const initialPrompt = formValue(values, 'initialPrompt');
                if (initialPrompt.trim())
                    payload.initialPrompt = initialPrompt;
                if (formValue(values, 'persistentVolume')) {
                    payload.volumeClaimTemplate = {
                        accessModes: [formValue(values, 'accessMode')],
                        resources: { requests: { storage: formValue(values, 'storageRequest').trim() } },
                    };
                    const storageClassName = formValue(values, 'storageClassName').trim();
                    if (storageClassName || state.sourceStorageClassNamePresent) {
                        payload.volumeClaimTemplate.storageClassName = storageClassName;
                    }
                }
                created = await api('/api/sessions', {
                    method: 'POST',
                    body: JSON.stringify(payload),
                });
            }
            elements.dialog.close();
            elements.form.reset();
            state.sourceGeneration += 1;
            setSourceLoading(false);
            state.selectedAgentConfigs = [];
            state.sourceStorageClassNamePresent = false;
            state.loadedSource = null;
            elements.formMode.disabled = false;
            elements.namespace.value = state.namespace;
            elements.yaml.value = '';
            elements.sessionSourceStatus.hidden = true;
            elements.sessionSourceStatus.textContent = '';
            updateVolumeClaimFields();
            setCreationMode('form');
            renderSessionSourceOptions();
            renderSectionOptions();
            renderCredentialOptions();
            renderWorkspaceOptions();
            renderAgentConfigOptions();
            await Promise.all([loadSessions(), loadOptions()]);
            const selected = state.sessions.find(item => sessionKey(item) === sessionKey(created));
            selectSession(selected || created);
        }
        catch (error) {
            elements.dialogError.textContent = errorMessage(error);
        }
        finally {
            setCreatingSession(false);
        }
    });
    function openDisplayNameDialog(session = state.selected) {
        if (!session || state.displayNameSaving)
            return;
        state.displayNameSession = session;
        elements.displayNameDialogError.textContent = '';
        elements.displayNameDialogDescription.textContent = `Set a display name for Session ${session.namespace}/${session.name} without changing its Kubernetes resource name.`;
        elements.displayNameInput.value = sessionDisplayName(session) === session.name ? '' : sessionDisplayName(session);
        elements.displayNameInput.placeholder = session.name;
        elements.displayNameDialog.showModal();
        window.setTimeout(() => elements.displayNameInput.focus(), 0);
    }
    function setDisplayNameSaving(saving) {
        state.displayNameSaving = saving;
        elements.displayNameInput.disabled = saving;
        elements.saveDisplayNameButton.disabled = saving;
        elements.displayNameDialog.setAttribute('aria-busy', String(saving));
        document.querySelectorAll('.close-display-name-dialog').forEach(button => {
            button.disabled = saving;
        });
    }
    function closeDisplayNameDialog() {
        if (state.displayNameSaving)
            return;
        state.displayNameSession = null;
        elements.displayNameDialog.close();
    }
    function handleDisplayNameDialogCancel(event) {
        if (state.displayNameSaving) {
            event.preventDefault();
            return;
        }
        state.displayNameSession = null;
    }
    elements.displayNameButton.addEventListener('click', () => openDisplayNameDialog());
    document.querySelectorAll('.close-display-name-dialog').forEach(button => {
        button.addEventListener('click', closeDisplayNameDialog);
    });
    elements.displayNameDialog.addEventListener('cancel', handleDisplayNameDialogCancel);
    elements.displayNameForm.addEventListener('submit', async (event) => {
        event.preventDefault();
        if (state.displayNameSaving)
            return;
        const session = state.displayNameSession;
        if (!session) {
            state.displayNameSession = null;
            elements.displayNameDialog.close();
            return;
        }
        const displayName = elements.displayNameInput.value.trim();
        if ((displayName || session.name) === sessionDisplayName(session)) {
            state.displayNameSession = null;
            elements.displayNameDialog.close();
            return;
        }
        elements.displayNameDialogError.textContent = '';
        setDisplayNameSaving(true);
        try {
            await saveSessionDisplayName(session, displayName);
            elements.displayNameDialog.close();
            state.displayNameSession = null;
            showToast(displayName ? 'Session renamed' : 'Session name reset');
        }
        catch (error) {
            elements.displayNameDialogError.textContent = errorMessage(error);
        }
        finally {
            setDisplayNameSaving(false);
        }
    });
    function updateSelectedSectionField() {
        updateCustomSectionField(elements.sectionChoice, elements.sectionChoiceCustom);
        elements.saveSectionButton.hidden = elements.sectionChoiceCustom.hidden;
    }
    function closeSessionSectionEditor() {
        elements.sectionForm.classList.remove('mobile-open');
    }
    function openSessionSectionEditor(session) {
        closeSessionActionsMenu();
        if (!state.selected || sessionKey(state.selected) !== sessionKey(session) || selectedSubsession())
            selectSession(session, false, { subsessionID: '' });
        elements.sectionForm.classList.add('mobile-open');
        elements.sectionChoice.focus();
        try {
            elements.sectionChoice.showPicker?.();
        }
        catch (_) {
            // Keep the focused select usable when the browser refuses to open its picker.
        }
    }
    function renderSelectedSessionSection(session, preserveEditing = true) {
        elements.sectionForm.hidden = !session;
        if (!session) {
            elements.sectionForm.dataset.session = '';
            elements.sectionChoiceCustom.value = '';
            populateSectionSelect(elements.sectionChoice, '', 'Choose section');
            updateSelectedSectionField();
            elements.sectionChoice.disabled = true;
            return;
        }
        const sessionID = sessionKey(session);
        const editing = preserveEditing
            && elements.sectionForm.dataset.session === sessionID
            && createsNewSection(elements.sectionChoice);
        elements.sectionForm.dataset.session = sessionID;
        if (!editing) {
            elements.sectionChoiceCustom.value = '';
            const emptyLabel = session.section ? 'Unsectioned (remove assignment)' : 'Choose section';
            populateSectionSelect(elements.sectionChoice, session.section || '', emptyLabel);
        }
        updateSelectedSectionField();
        elements.sectionChoice.disabled = state.sectionSaving;
    }
    function setSectionSaving(saving) {
        state.sectionSaving = saving;
        const disabled = saving || !state.selected;
        elements.sectionChoice.disabled = disabled;
        elements.sectionChoiceCustom.disabled = disabled;
        elements.saveSectionButton.disabled = disabled;
        elements.sectionForm.setAttribute('aria-busy', String(saving));
    }
    async function saveSelectedSessionSection(section) {
        const session = state.selected;
        if (!session || state.sectionSaving)
            return;
        if (section === (session.section || '')) {
            renderSelectedSessionSection(session, false);
            closeSessionSectionEditor();
            return;
        }
        const creating = createsNewSection(elements.sectionChoice);
        setSectionSaving(true);
        try {
            await saveSessionSectionAssignment(session, section);
            if (state.selected && sessionKey(state.selected) === sessionKey(session)) {
                renderSelectedSessionSection(state.selected, false);
            }
            closeSessionSectionEditor();
            showToast(section ? `Moved Session to ${section}` : 'Moved Session to Unsectioned');
        }
        catch (error) {
            if (!creating && state.selected && sessionKey(state.selected) === sessionKey(session)) {
                renderSelectedSessionSection(session, false);
            }
            showToast(errorMessage(error));
        }
        finally {
            setSectionSaving(false);
        }
    }
    elements.sectionChoice.addEventListener('change', () => {
        updateSelectedSectionField();
        if (!elements.sectionChoiceCustom.hidden) {
            elements.sectionChoiceCustom.focus();
            return;
        }
        void saveSelectedSessionSection(elements.sectionChoice.value);
    });
    elements.sectionChoiceCustom.addEventListener('input', () => {
        validateCustomSectionField(elements.sectionChoice, elements.sectionChoiceCustom);
    });
    elements.cancelSectionButton.addEventListener('click', closeSessionSectionEditor);
    elements.sectionForm.addEventListener('submit', async (event) => {
        event.preventDefault();
        if (state.sectionSaving || !createsNewSection(elements.sectionChoice))
            return;
        validateCustomSectionField(elements.sectionChoice, elements.sectionChoiceCustom);
        if (!elements.sectionForm.reportValidity())
            return;
        await saveSelectedSessionSection(elements.sectionChoiceCustom.value.trim());
    });
    async function deleteSession(session) {
        if (!session || !window.confirm(`Delete Session ${session.namespace}/${session.name}? The live conversation will end.`))
            return;
        try {
            await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}`, { method: 'DELETE' });
            discardSessionView(session);
            clearPromptDraft(session);
            clearAttachmentDraft(session);
            if (state.selected && sessionKey(state.selected) === sessionKey(session))
                selectSession(null);
            await loadSessions();
            showToast('Session deleted');
        }
        catch (error) {
            showToast(errorMessage(error));
        }
    }
    async function resetSession(session) {
        if (!session || session.resetting || !window.confirm(`Reset Session ${session.namespace}/${session.name}? This permanently deletes its conversation history and all workspace changes.`))
            return;
        try {
            const resetting = await api(`/api/sessions/${encodeURIComponent(session.namespace)}/${encodeURIComponent(session.name)}/reset`, { method: 'POST' });
            discardSessionView(session);
            clearPromptDraft(session);
            clearAttachmentDraft(session);
            if (state.selected && sessionKey(state.selected) === sessionKey(session)) {
                closeSocket();
                resetCurrentSessionView();
                state.currentView = null;
                selectSession(resetting);
            }
            await loadSessions();
            showToast('Session reset requested');
        }
        catch (error) {
            showToast(errorMessage(error));
        }
    }
    elements.resumeButton.addEventListener('click', resumeSelectedSession);
    elements.suspendButton.addEventListener('click', suspendSelectedSession);
    elements.deleteButton.addEventListener('click', () => deleteSession(state.selected));
    elements.resetButton.addEventListener('click', () => resetSession(state.selected));
    elements.sessionActionRename.addEventListener('click', () => {
        const session = sessionActionsTarget();
        closeSessionActionsMenu();
        openDisplayNameDialog(session);
    });
    elements.sessionActionSection.addEventListener('click', () => {
        const session = sessionActionsTarget();
        if (session)
            openSessionSectionEditor(session);
    });
    elements.sessionActionNotifications.addEventListener('click', event => {
        void runSessionMenuAction(event, toggleSessionNotifications);
    });
    elements.sessionActionArtifact.addEventListener('click', () => {
        const session = sessionActionsTarget();
        closeSessionActionsMenu(true);
        if (session)
            openArtifactDialog(session);
    });
    elements.sessionArtifacts.addEventListener('click', () => {
        if (state.selected)
            openArtifactDialog(state.selected);
    });
    elements.sessionActionLifecycle.addEventListener('click', event => {
        void runSessionMenuAction(event, toggleSessionSuspension);
    });
    elements.sessionActionReset.addEventListener('click', event => {
        void runSessionMenuAction(event, resetSession);
    });
    elements.sessionActionDelete.addEventListener('click', event => {
        void runSessionMenuAction(event, deleteSession);
    });
    elements.sessionActionsMenu.addEventListener('keydown', event => {
        const items = Array.from(elements.sessionActionsMenu.querySelectorAll('[role="menuitem"]'))
            .filter(item => !item.disabled && !item.hidden);
        if (!items.length)
            return;
        let index = items.indexOf(document.activeElement);
        if (event.key === 'ArrowDown')
            index = (index + 1) % items.length;
        else if (event.key === 'ArrowUp')
            index = (index - 1 + items.length) % items.length;
        else if (event.key === 'Home')
            index = 0;
        else if (event.key === 'End')
            index = items.length - 1;
        else
            return;
        event.preventDefault();
        items[index].focus();
    });
    elements.sessionActionsMenu.addEventListener('focusout', handleSessionActionsFocusOut);
    elements.conversationTab.addEventListener('click', () => setActiveView('conversation'));
    elements.changesTab.addEventListener('click', () => setActiveView('changes'));
    elements.changesScope.addEventListener('change', changeChangesComparison);
    elements.changesBase.addEventListener('change', changeChangesComparison);
    elements.terminalTab.addEventListener('click', () => setActiveView('terminal'));
    elements.viewChoice.addEventListener('change', () => setActiveView(elements.viewChoice.value));
    elements.viewTabs.addEventListener('keydown', handleViewTabKeydown);
    elements.currentRequestButton.addEventListener('click', jumpToCurrentRequest);
    elements.messages.addEventListener('scroll', scheduleCurrentRequestUpdate);
    elements.jumpToLatest.addEventListener('click', jumpToLatest);
    elements.messages.addEventListener('scroll', handleMessagesScroll);
    elements.messages.addEventListener('scroll', scheduleCompletionRead);
    window.addEventListener('pagehide', () => {
        sessionTerminal.close();
        if (!elements.terminalView.hidden)
            setActiveView('conversation');
    });
    function interruptActiveTurn() {
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN || !state.activeTurn || state.interrupting)
            return;
        state.interrupting = true;
        updateComposerAction();
        refreshSessionProgress();
        state.socket.send(JSON.stringify({ type: 'interrupt' }));
    }
    elements.overviewButton.addEventListener('click', () => setConsoleView('overview'));
    elements.sessionsButton.addEventListener('click', () => setConsoleView('sessions'));
    bindSessionGraph();
    elements.sessionGraphButton.addEventListener('click', () => setConsoleView('sessionGraph'));
    requiredElement('#session-list-button').addEventListener('click', () => setConsoleView('sessions'));
    elements.sessionGraphCurrent.addEventListener('change', renderSessionGraph);
    elements.sessionGraphTeam.addEventListener('change', renderSessionGraph);
    elements.sessionGraphClear.addEventListener('click', () => {
        elements.sessionSearchInput.value = '';
        clearSessionSearch();
    });
    elements.resourcesButton.addEventListener('click', () => setConsoleView('resources'));
    elements.adminButton.addEventListener('click', () => setConsoleView('admin'));
    elements.addMember.addEventListener('click', () => openMemberDialog());
    elements.memberForm.addEventListener('submit', event => {
        event.preventDefault();
        void saveMember();
    });
    requiredElement('#cancel-member').addEventListener('click', () => elements.memberDialog.close());
    elements.memberDialog.addEventListener('close', () => { state.memberEditing = null; });
    requiredElement('#refresh-admin').addEventListener('click', () => { void loadAdmin(); });
    elements.adminForm.addEventListener('submit', event => {
        event.preventDefault();
        void saveAdminResource();
    });
    document.querySelectorAll('.close-admin-editor').forEach(button => {
        button.addEventListener('click', () => elements.adminEditor.close());
    });
    elements.adminEditor.addEventListener('close', () => {
        state.adminEditorGeneration += 1;
        state.adminEditing = null;
    });
    elements.resourceDiagramTab.addEventListener('click', () => setResourceView('diagram'));
    elements.resourceInventoryTab.addEventListener('click', () => setResourceView('inventory'));
    requiredElement('.resource-view-tabs').addEventListener('keydown', event => handleResourceViewTabKeydown(event));
    window.matchMedia(mobileGraphQuery).addEventListener('change', () => {
        if (!elements.resourceDiagramPanel.hidden)
            renderResourceDiagram();
    });
    elements.graphTypeOptions.addEventListener('change', event => {
        const input = event.target;
        setGraphTypes([input.value], input.checked);
    });
    requiredElement('#graph-types-all').addEventListener('click', () => setGraphTypes(resourceCollections().map(c => c.resource), true));
    requiredElement('#graph-types-none').addEventListener('click', () => setGraphTypes(resourceCollections().map(c => c.resource), false));
    elements.resourceRelationshipFocus.addEventListener('change', renderResourceDiagram);
    elements.resourceKind.addEventListener('change', () => {
        elements.resourceStatus.value = '';
        renderResources();
    });
    elements.sessionSearchForm.addEventListener('submit', event => {
        event.preventDefault();
        void searchSessions();
    });
    elements.sessionSearchInput.addEventListener('input', clearSessionSearch);
    elements.resourceSearch.addEventListener('input', renderResources);
    elements.backToResources.addEventListener('click', event => {
        if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
            return;
        event.preventDefault();
        closeResourceDetail();
    });
    elements.resourceStatus.addEventListener('change', renderResources);
    elements.resourceSort.addEventListener('change', renderResources);
    requiredElement('#refresh-resources').addEventListener('click', () => { void loadResources(); });
    document.querySelectorAll('.close-resource-detail').forEach(button => {
        button.addEventListener('click', () => closeResourceDetail());
    });
    elements.resourceDetailPanel.addEventListener('keydown', event => {
        if (event.key === 'Escape') {
            event.preventDefault();
            closeResourceDetail();
        }
    });
    requiredElement('#resource-detail-show-diagram').addEventListener('click', showResourceDetailDiagram);
    elements.resourceDetailSummaryTab.addEventListener('click', () => setResourceDetailView('summary'));
    elements.resourceDetailRelationshipsTab.addEventListener('click', () => setResourceDetailView('relationships'));
    elements.taskSpawnerRunForm.addEventListener('submit', runTaskSpawner);
    elements.taskSpawnerLifecycleButton.addEventListener('click', toggleTaskSpawnerSuspension);
    elements.resourceDetailLogsTab.addEventListener('click', () => setResourceDetailView('logs'));
    elements.resourceDetailManifestTab.addEventListener('click', () => setResourceDetailView('manifest'));
    elements.resourceDetailTabs.addEventListener('keydown', handleResourceDetailTabKeydown);
    elements.refreshResourceLogs.addEventListener('click', () => {
        if (state.resourceDetailTask)
            void loadResourceTaskLogs(state.resourceDetailTask, state.resourceDetailGeneration);
    });
    requiredElement('#refresh-console').addEventListener('click', () => {
        void refreshConsole();
    });
    requiredElement('#logout').addEventListener('click', async () => {
        state.browserAlertsEnabled = false;
        await removePushSubscription().catch(error => showToast(errorMessage(error)));
        await closeBrowserNotifications();
        const result = await api('/api/logout', { method: 'POST' }).catch(() => undefined);
        window.location.replace(result?.logoutURL || '/login');
    });
    function setSidebarOpen(open) {
        elements.sidebar.classList.toggle('open', open);
        if (!open)
            elements.consoleSettings.open = false;
        for (const button of document.querySelectorAll('.open-sidebar-button')) {
            button.setAttribute('aria-expanded', String(open));
        }
    }
    document.querySelectorAll('.open-sidebar-button').forEach(button => {
        button.addEventListener('click', () => setSidebarOpen(true));
    });
    elements.closeSidebar.addEventListener('click', () => setSidebarOpen(false));
    elements.sidebarScrim.addEventListener('click', () => setSidebarOpen(false));
    elements.sidebarScroll.addEventListener('scroll', () => closeSessionActionsMenu());
    window.addEventListener('resize', () => {
        resizeComposer();
        closeSessionActionsMenu();
        scheduleCurrentRequestUpdate();
        updateJumpToLatest();
    });
    document.addEventListener('pointerdown', event => {
        if (elements.sessionActionsMenu.hidden)
            return;
        const target = event.target;
        if (elements.sessionActionsMenu.contains(target) || state.sessionActionTrigger?.contains(target))
            return;
        closeSessionActionsMenu();
    });
    document.addEventListener('keydown', event => {
        if (event.key === 'Escape' && elements.consoleSettings.open) {
            event.preventDefault();
            elements.consoleSettings.open = false;
            elements.settingsButton.focus();
            return;
        }
        if (event.key === 'Escape' && !elements.sessionActionsMenu.hidden) {
            event.preventDefault();
            closeSessionActionsMenu(true);
            return;
        }
        if (event.key === 'Escape' && elements.sidebar.classList.contains('open'))
            setSidebarOpen(false);
    });
    bindConsoleSettings();
    elements.conversationParent.addEventListener('click', () => {
        if (state.selected)
            selectSession(state.selected, false, { subsessionID: '' });
    });
    elements.cancelSubsession.addEventListener('click', () => elements.subsessionDialog.close());
    elements.subsessionDialog.addEventListener('cancel', event => {
        if (state.subsessionRequestID)
            event.preventDefault();
    });
    elements.subsessionForm.addEventListener('submit', event => {
        event.preventDefault();
        if (!state.socket || state.socket.readyState !== WebSocket.OPEN || state.subsessionRequestID)
            return;
        state.subsessionRequestID = sessionRequestID('subsession');
        state.subsessionRequestText = elements.subsessionName.value;
        elements.subsessionError.textContent = '';
        elements.subsessionError.hidden = true;
        submitSubsession();
        renderSubsessionForm();
        renderSessions();
    });
    elements.browserAlerts.addEventListener('change', toggleBrowserAlerts);
    elements.browserAlertsTest.addEventListener('click', testBrowserNotification);
    elements.markCompletedRead.addEventListener('click', markAllCompletedRead);
    window.addEventListener('focus', renderBrowserAlerts);
    window.addEventListener('focus', scheduleCompletionRead);
    window.addEventListener('resize', scheduleCompletionRead);
    document.addEventListener('visibilitychange', scheduleCompletionRead);
    document.addEventListener('visibilitychange', syncSessionArtifacts);
    navigator.serviceWorker?.addEventListener('message', event => {
        if (event.data?.type === 'notification.clicked' && event.data.session)
            void openNotificationSession(event.data.session);
    });
    window.addEventListener('storage', event => {
        if (event.key === 'kelos-console-namespace' || event.key === null) {
            pushSubscriptionRefreshed = 0;
            pushSubscriptionActive = false;
        }
        if (event.key === browserAlertsStorageKey || event.key === null)
            loadBrowserAlertPreference();
    });
    loadBrowserAlertPreference();
    const configReady = loadConfig();
    const consoleReady = configReady.then(discoverNamespaces => {
        if (discoverNamespaces)
            void refreshNamespaces().catch(error => showToast(errorMessage(error)));
        return Promise.all([loadOptions(), loadSessions(), loadResources()]);
    }).then(() => {
        setConsoleView('overview');
        if (!state.browserAlertsEnabled) {
            void removePushSubscription().catch(error => { state.browserAlertsMessage = errorMessage(error); renderBrowserAlerts(); });
        }
    }).catch(error => showToast(error.message));
    window.addEventListener('popstate', () => { void applyConsoleLocation(); });
    void applyConsoleLocation();
    window.setInterval(() => loadSessions({ quiet: true }), 5000);
    window.setInterval(() => loadResources({ quiet: true }), 10000);
    window.setInterval(() => {
        if (!elements.sessionsView.hidden && !elements.changes.hidden && !document.hidden)
            requestWorkspaceChanges();
    }, 5000);
}
