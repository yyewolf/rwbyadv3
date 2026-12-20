// The Activity and its previews drive the Discord SDK and mock fetchers
// against query params at startup: they only ever run in a browser, and the
// Discord proxy opens them with a frame_id in the query that prerendering
// may not read.
export const ssr = false;
