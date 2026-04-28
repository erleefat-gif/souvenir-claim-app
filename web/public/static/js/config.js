import { fetchData } from './static/js/utils.js';

export const initConfig = (app) => {
    return {
        async loadConfig() {
            app.config = await fetchData('/config');
        },
        
        async saveConfig(formData) {
            await fetchData('/config', {
                method: 'POST',
                body: JSON.stringify(formData)
            });
            await this.loadConfig();
        }
    }
}