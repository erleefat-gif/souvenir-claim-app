import { fetchData, showMessage } from './static/js/utils.js';

export const initMonitor = (app) => {
    return {
        async checkServiceHealth() {
            // 保持原有检测逻辑
            const health = await fetchData('/health');
            app.healthStatus = health;
        },
        
        renderStatus() {
            return `
            <div class="grid grid-cols-2 gap-4">
                ${this.renderServiceCard('MySQL', app.healthStatus.mysql)}
                ${this.renderServiceCard('Redis', app.healthStatus.redis)}
            </div>`;
        },
        
        renderServiceCard(name, status) {
            return `<div class="p-4 rounded-lg ${status ? 'bg-green-50' : 'bg-red-50'}">
                <h3 class="font-semibold mb-2">${name} 状态</h3>
                <p>版本: ${app.healthStatus[`${name.toLowerCase()}_version`]}</p>
                <div class="mt-2">
                    <span class="${status ? 'text-green-600' : 'text-red-600'}">
                        ${status ? '✅ 正常' : '❌ 异常'}
                    </span>
                </div>
            </div>`;
        }
    }
}