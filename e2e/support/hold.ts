import type { Page, Route } from '@playwright/test';

type Url = Parameters<Page['route']>[0];

// holdRoute sends each request of the page to url to answer, which gets a
// promise that ends at the release. The returned function releases the requests,
// waits until each has its answer, and removes the route.
export async function holdRoute(
  page: Page,
  url: Url,
  answer: (route: Route, released: Promise<void>) => Promise<void>,
): Promise<() => Promise<void>> {
  let release = () => {};
  const released = new Promise<void>((resolve) => (release = resolve));
  const answers: Promise<void>[] = [];
  const handler = (route: Route) => {
    const answered = answer(route, released);
    answers.push(answered);
    return answered;
  };
  await page.route(url, handler);
  return async () => {
    release();
    await Promise.all(answers);
    await page.unroute(url, handler);
  };
}
