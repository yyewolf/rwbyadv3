// The panel is a client-rendered app: it reads query params at startup and
// every API call answers per session, so prerendering bakes only the shell.
export const prerender = true;
export const ssr = false;
export const trailingSlash = 'always';
