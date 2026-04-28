const API_BASE = '/admin'; // Admin API Base Path

const getCookie = (name) => {
    const match = document.cookie.match(new RegExp('(^|;)\\s*' + name + '\\s*=\\s*([^;]+)'));
    return match ? decodeURIComponent(match[2]) : null;
};

export const fetchData = async (endpoint, options = {}) => {
    try {
        const headers = {
            'Content-Type': 'application/json',
            ...options.headers
        };

        // 自动注入 CSRF Token
        const csrfToken = getCookie('XSRF-TOKEN');
        if (csrfToken && (!options.method || options.method !== 'GET')) {
            headers['X-CSRF-Token'] = csrfToken;
        }

        const res = await fetch(`${API_BASE}${endpoint}`, {
            ...options,
            headers
        });
        
        if (res.status === 401) window.location.href = '/admin/login';
        if (!res.ok) throw new Error(await res.text());
        
        return await res.json();
    } catch (error) {
        showMessage(`请求失败: ${error.message}`, 'error');
        throw error;
    }
};

export const showMessage = (text, type = 'success') => {
    const msgEl = document.createElement('div');
    msgEl.className = `fixed top-4 right-4 px-6 py-3 rounded-lg shadow-lg 
        ${type === 'error' ? 'bg-red-100 text-red-700' : 'bg-green-100 text-green-700'}`;
    msgEl.textContent = text;
    document.body.appendChild(msgEl);
    setTimeout(() => msgEl.remove(), 3000);
};