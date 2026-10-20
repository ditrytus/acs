import { Given } from '../support/fixtures.ts';

Given('an empty project', async ({ world }) => {
  world.tasks.clear();
});
