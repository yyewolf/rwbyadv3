// Admin pages read query params at startup and serve nobody but their
// operator: keep them out of the prerendered output.
export const ssr = false;
