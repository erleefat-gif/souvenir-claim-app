// Vue app assembly layer for the admin console.
function buildAdminAppOptions() {
  return {
    data: window.createAdminDashboardState,
    computed: {
      ...window.adminDashboardComputed,
    },
    methods: {
      ...window.adminDashboardTemplateMethods,
      ...window.adminDashboardCoreMethods,
      ...window.adminDashboardActivityMethods,
      ...window.adminDashboardRoutingMethods,
      ...window.adminDashboardSubmissionAnalyticsMethods,
      ...window.adminDashboardUserLinkConfigMethods,
    },
    mounted() {
      window.addEventListener("hashchange", this.handleHashChange);
      window.addEventListener("keydown", this.handleGlobalKeydown);
      this.restoreSidebarState();

      if (!window.location.hash) {
        window.location.hash = "#/activities";
      } else {
        this.handleHashChange();
      }

      this.serviceTimer = window.setInterval(() => {
        this.fetchServiceStatus();
      }, 60000);
    },
    beforeUnmount() {
      window.removeEventListener("hashchange", this.handleHashChange);
      window.removeEventListener("keydown", this.handleGlobalKeydown);
      if (this.serviceTimer) {
        window.clearInterval(this.serviceTimer);
      }
    },
  };
}

function initAdminApp() {
  Vue.createApp(buildAdminAppOptions()).mount("#app");
}

if (window.adminPartialsReady && typeof window.adminPartialsReady.then === "function") {
  window.adminPartialsReady.finally(initAdminApp);
} else {
  initAdminApp();
}
