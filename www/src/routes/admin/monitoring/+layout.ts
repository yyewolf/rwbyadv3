// The dashboard is a client-rendered app: every API call answers per
// session, so prerendering bakes only the shell.
export const prerender = true;
export const ssr = false;
export const trailingSlash = 'always';
