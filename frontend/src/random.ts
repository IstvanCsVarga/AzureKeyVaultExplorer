const characters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";

/**
 * random makes a value that nobody can guess: 32 letters and digits are 190
 * bits. Others can break connection strings and scripts. Some services only take
 * a password with capitals, small letters and digits, so it has all three.
 */
export function random(): string {
  let value = "";
  while (value.length < 32) {
    // Six bits stand for one of 64. The two that are too many are left out, so that all others stay as likely.
    const c = characters[crypto.getRandomValues(new Uint8Array(1))[0] & 63];
    if (c) value += c;
  }
  return /[A-Z]/.test(value) && /[a-z]/.test(value) && /\d/.test(value) ? value : random();
}
