// Whether the board answers the page, and how old the page's picture of it is.
// Nothing here touches the page.

// createFreshness keeps what the page knows from its stream and its reads of
// the tasks, since the time now. Its state is "live" while the stream is open
// and the last read worked, "lost" after the stream broke or a read failed, and
// "connecting" before the first of these. answered is the last time at which
// the board answered, and pictured that of the last read that worked, null
// before the first.
export function createFreshness(now) {
  let streaming = false;
  let worked = false;
  let broken = false;
  let answered = now;
  let pictured = null;
  // The numbers of the last read that started and of the last one that counts:
  // a read that ends after a newer one, or after the stream broke, does not.
  let started = 0;
  let settled = 0;

  const state = () => (streaming && worked ? "live" : broken ? "lost" : "connecting");

  return {
    state,
    get streaming() {
      return streaming;
    },
    get answered() {
      return answered;
    },
    get pictured() {
      return pictured;
    },
    // heard takes an opening or a frame of the stream. While the page is not
    // up to date, the stream alone is no answer.
    heard(at) {
      streaming = true;
      if (state() === "live") answered = at;
    },
    broke() {
      streaming = false;
      worked = false;
      broken = true;
      settled = started;
    },
    // load takes the start of a read. The caller tells its end with ok or fail.
    load() {
      const mine = ++started;
      const counts = () => {
        if (mine <= settled) return false;
        settled = mine;
        return true;
      };
      return {
        ok(at) {
          if (!counts()) return;
          worked = true;
          answered = pictured = at;
        },
        fail() {
          if (!counts()) return;
          worked = false;
          broken = true;
        },
      };
    },
  };
}
