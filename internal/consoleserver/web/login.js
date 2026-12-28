"use strict";
{
    function requiredElement(selector) {
        const element = document.querySelector(selector);
        if (!element)
            throw new Error(`Missing required element: ${selector}`);
        return element;
    }
    const form = requiredElement('#login-form');
    const input = requiredElement('#token');
    const error = requiredElement('#login-error');
    const reveal = requiredElement('#reveal');
    const query = new URLSearchParams(window.location.search);
    const next = query.get('next') || '';
    const artifact = /^\/artifacts\/[A-Z2-7]{26}\/$/.test(next);
    if (artifact) {
        // A link from another site omits the Strict cookie until the login page makes a same-origin request.
        void fetch('/api/config', { cache: 'no-store', redirect: 'error' }).then(response => {
            if (response.ok)
                window.location.replace(next);
        }).catch(() => { });
    }
    reveal.addEventListener('click', () => {
        const hidden = input.type === 'password';
        input.type = hidden ? 'text' : 'password';
        reveal.textContent = hidden ? 'Hide' : 'Show';
    });
    form.addEventListener('submit', async (event) => {
        event.preventDefault();
        error.textContent = '';
        const button = requiredElement('#login-form button[type="submit"]');
        button.disabled = true;
        try {
            const response = await fetch('/api/login', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ token: input.value }),
            });
            if (!response.ok) {
                const body = await response.json().catch(() => ({}));
                throw new Error(body.error || 'Sign-in failed');
            }
            if (artifact) {
                window.location.replace(next);
                return;
            }
            const path = /^\/namespaces\/[a-z0-9.-]+\/(?:sessions(?:\/[a-z0-9.-]+)?|resources(?:\/[a-z]+\/[a-z0-9.-]+)?)\/?$/.test(next) ? next : '/';
            for (const key of [...query.keys()]) {
                if (!['namespace', 'session', 'uid', 'sessionView'].includes(key))
                    query.delete(key);
            }
            const search = query.toString();
            window.location.replace(`${path}${search ? `?${search}` : ''}`);
        }
        catch (cause) {
            error.textContent = cause instanceof Error ? cause.message : String(cause);
            input.focus();
            input.select();
        }
        finally {
            button.disabled = false;
        }
    });
}
