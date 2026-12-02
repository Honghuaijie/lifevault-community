// The installed COS SDK exposes an optional Request transport hook, but its
// declarations omit the hook and the default XHR adapter.
declare module 'cos-js-sdk-v5/lib/request' {
  const request: (options: unknown, callback: (result: unknown) => void) => XMLHttpRequest
  export default request
}
