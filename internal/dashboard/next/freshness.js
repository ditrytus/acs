// Whether the board answers the page, and since when it does not. Nothing here
// touches the page.

// How long an open stream can give no frame before it counts as no answer, in
// milliseconds: three paces of the server's sign of life.
const SILENT_AFTER = 15000;
// A tick of the page's clock this long after the one before it shows that the
// page did not run, so that time says nothing of the server. It does not follow
// from the server's pace.
const LATE = 5000;

// createFreshness keeps what the page knows from its stream and its reads of
// the board, since the time now. Its state is "live" while the stream is open
// and the last read worked, "lost" after the stream broke or fell silent or a
// read failed, and "connecting" before the first of these. answered is the last
// time at which the board answered, and readAt that of the last read that
// worked, null before the first.
export function createFreshness(now) {
  let streaming = false;
  let worked = false;
  let broken = false;
  let answered = now;
  let readAt = null;
  let lostAt = null;
  let heardAt = now;
  let listenedAt = now;
  // The numbers of the last read that started and of the last one that counts:
  // a read that ends after a newer one, or after the stream broke or fell
  // silent, does not.
  let started = 0;
  let settled = 0;

  const state = () => (streaming && worked ? "live" : broken ? "lost" : "connecting");

  const lose = (at) => {
    if (state() !== "lost") lostAt = at;
    broken = true;
  };

  const broke = (at) => {
    lose(at);
    streaming = false;
    worked = false;
    settled = started;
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
      heardAt = at;
      if (state() === "live") answered = at;
    },
    broke,
    // listen takes each tick of the page's clock: an open stream that gave no
    // frame for [SILENT_AFTER] of the page's own running counts as broken until
    // its next frame. It returns true when it finds such a silence.
    listen(at) {
      if (at - listenedAt > LATE) heardAt = at;
      listenedAt = at;
      const silent = streaming && at - heardAt >= SILENT_AFTER;
      if (silent) broke(at);
      return silent;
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
