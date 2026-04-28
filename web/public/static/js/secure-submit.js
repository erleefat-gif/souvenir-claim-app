(function () {
  const encoder = new TextEncoder();
  let cachedConfig = null;
  let cachedPublicKey = null;

  function toBase64(buffer) {
    const bytes = buffer instanceof Uint8Array ? buffer : new Uint8Array(buffer);
    let binary = "";
    for (let index = 0; index < bytes.length; index += 1) {
      binary += String.fromCharCode(bytes[index]);
    }
    return window.btoa(binary);
  }

  function fromBase64(base64) {
    const binary = window.atob(base64);
    const bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index += 1) {
      bytes[index] = binary.charCodeAt(index);
    }
    return bytes.buffer;
  }

  async function loadConfig(forceRefresh = false) {
    if (cachedConfig && cachedPublicKey && !forceRefresh) {
      return { config: cachedConfig, publicKey: cachedPublicKey };
    }

    const secureConfigUrl = window.appRuntime ? window.appRuntime.apiUrl("/api/secure/config") : "/api/secure/config";
    const response = await fetch(secureConfigUrl, {
      credentials: "same-origin",
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || !payload.data || (!payload.data.enabled && !payload.data.allowPlaintextSubmit)) {
      throw new Error((payload && payload.error) || "提交加密配置加载失败");
    }

    cachedConfig = payload.data;

    if (!window.crypto || !window.crypto.subtle) {
      if (cachedConfig.allowPlaintextSubmit) {
        return { config: cachedConfig, publicKey: null, isPlaintext: true };
      }
      throw new Error("当前浏览器环境不支持提交加密，且服务端未开启明文降级。请使用 HTTPS 环境后重试。");
    }

    if (payload.data.public_key) {
      const publicKey = await window.crypto.subtle.importKey(
        "spki",
        fromBase64(payload.data.public_key),
        {
          name: "RSA-OAEP",
          hash: "SHA-256",
        },
        false,
        ["encrypt"]
      );
      cachedPublicKey = publicKey;
    }
    
    return { config: cachedConfig, publicKey: cachedPublicKey, isPlaintext: false };
  }

  async function encryptRequestBody(plainPayload) {
    const { config, publicKey, isPlaintext } = await loadConfig();
    
    if (isPlaintext) {
      // 服务端允许明文降级时，直接将原始数据返回，并由外层组装
      return plainPayload;
    }

    const aesKey = await window.crypto.subtle.generateKey(
      { name: "AES-GCM", length: 256 },
      true,
      ["encrypt"]
    );
    const iv = window.crypto.getRandomValues(new Uint8Array(12));
    const rawKey = await window.crypto.subtle.exportKey("raw", aesKey);
    const ciphertext = await window.crypto.subtle.encrypt(
      { name: "AES-GCM", iv },
      aesKey,
      encoder.encode(JSON.stringify(plainPayload))
    );
    const encryptedKey = await window.crypto.subtle.encrypt(
      { name: "RSA-OAEP" },
      publicKey,
      rawKey
    );

    return {
      packet_version: "v1",
      encrypted_packet: {
        alg: config.algorithm || "RSA-OAEP-256+A256GCM",
        key_id: config.key_id || "",
        encrypted_key: toBase64(encryptedKey),
        iv: toBase64(iv),
        ciphertext: toBase64(ciphertext),
      },
    };
  }

  window.secureSubmit = {
    encryptRequestBody,
    refreshConfig() {
      return loadConfig(true);
    },
  };
})();
