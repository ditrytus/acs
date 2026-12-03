// Whether the board answers the page, and since when it does not. Nothing here
// touches the page.

// createFreshness keeps what the page knows from its stream and its reads of
// the tasks, since the time now. Its state is "live" while the stream is open
// and the last read worked, "lost" after the stream broke or a read failed, and
// "connecting" before the first of these. answered is the last time at which
// the board answered, and readAt that of the last read that worked, null before
// the first.
export function createFreshness(now) {
  let streaming = false;
  let worked = false;
  let broken = false;
  let answered = now;
  let readAt = null;
  let lostAt = null;
  // The numbers of the last read that started and of the last one that counts:
  // a read that ends after a newer one, or after the stream broke, does not.
  let started = 0;
  let settled = 0;

  const state = () => (streaming && worked ? "live" : broken ? "lost" : "connecting");

  const lose = (at) => {
    if (state() !== "lost") lostAt = at;
    broken = true;
  };

  return {
    state,
    get streaming() {
      return streaming;
    },
    get answered() {
      return answered;
    },
    get readAt() {
      return readAt;
    },
    // asOf returns the time at which to judge the sessions: now, or while the
    // state is "lost" the time at which it became so.
    asOf: (now) => (state() === "lost" ? lostAt : now),
    // heard takes an opening or a frame of the stream. While the page is not
    // up to date, the stream alone is no answer.
    heard(at) {
      streaming = true;
      if (state() === "live") answered = at;
    },
    broke(at) {
      lose(at);
      streaming = false;
      worked = false;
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
          answered = readAt = at;
        },
        fail(at) {
          if (!counts()) return;
          lose(at);
          worked = false;
        },
      };
    },
  };
}
