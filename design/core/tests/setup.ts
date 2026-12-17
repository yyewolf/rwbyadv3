import { afterEach } from 'vitest';
import { cleanup } from '@testing-library/svelte';

// Same auto-cleanup the svelteTesting plugin would add, kept in-repo so the
// setup path always resolves inside the project.
afterEach(() => cleanup());
