export function siteIntegrations(env: NodeJS.ProcessEnv) {
  function read(key: string, pattern: RegExp) {
    const value = env[key]?.trim() ?? "";
    if (value && !pattern.test(value)) throw new Error("Invalid " + key);
    return value;
  }
  return {
    GA_MEASUREMENT_ID: read("GA_MEASUREMENT_ID", /^G-[A-Z0-9]+$/),
    GOOGLE_SITE_VERIFICATION: read("GOOGLE_SITE_VERIFICATION", /^[\w-]+$/),
    BING_SITE_VERIFICATION: read("BING_SITE_VERIFICATION", /^[\da-f]{32}$/i),
  };
}

export function publicPage(path: string) {
  return /^\/(?:zh-CN(?:\/|$))?(?:(?:download|technology|pricing)\/?|docs(?:\/[\w.-]+)*\/?)?$/.test(
    path,
  );
}
