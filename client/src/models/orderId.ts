// Order ids are 5 uppercase letters or digits (server/app/ids.go).
const ORDER_ID = /^[A-Z0-9]{5}$/;

// The share link ends in /order/<id> (see OrderRunSubmitted).
const ORDER_LINK = /\/order\/([^/?#]+)\/?(?:[?#].*)?$/i;

// parseOrderId reads an order id from what someone typed or pasted: the bare
// code, in any case, or the whole share link. It returns the id in the
// server's form, or undefined if the input holds no valid id.
export function parseOrderId(input: string): string | undefined {
  const trimmed = input.trim();
  const code = (trimmed.match(ORDER_LINK)?.[1] ?? trimmed).toUpperCase();
  return ORDER_ID.test(code) ? code : undefined;
}
