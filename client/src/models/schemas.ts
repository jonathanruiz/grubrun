import { z } from "zod";
import { parseOrderId } from "./orderId";

export interface OrderRunFormProps {
  name: string;
  email: string;
  location: string;
  max: number;
  ttlMinutes?: number;
}

export interface OrderRunProps {
  orderId: string;
  name: string;
  email: string;
  location: string;
  max: number;
  orders: OrderProps[];
  // How long the run was opened for, in minutes.
  ttlMinutes?: number;
  // When the run was created and when it stops taking orders, as RFC 3339
  // UTC strings from the server. Show them in the viewer's timezone.
  createdAt: string;
  expiresAt: string;
}
export interface OrderProps {
  name: string;
  order: string;
}

// Field limits. They match the server (server/app/validate.go), which
// rejects anything past them, so the form catches it first with a message.
export const LIMITS = {
  name: 50,
  email: 100,
  location: 80,
  order: 200,
  maxOrders: 99,
} as const;

// How long a run can stay open, in minutes. They match the server
// (server/app/validate.go): 1 minute to 24 hours, 1 hour by default.
export const TTL_LIMITS = {
  min: 1,
  max: 24 * 60,
  default: 60,
} as const;

// A required text field, trimmed, at most `max` characters.
const text = (field: string, max: number) =>
  z
    .string()
    .trim()
    .min(1, `${field} is required`)
    .max(max, `${field} must be at most ${max} characters`);

const ttlRange = `Enter minutes from ${TTL_LIMITS.min} to ${TTL_LIMITS.max} (24 hours)`;

export const OrderRunFormSchema = z.object({
  name: text("Name", LIMITS.name),
  email: text("Email", LIMITS.email).pipe(z.email("Invalid email address")),
  location: text("Location", LIMITS.location),
  max: z
    .number("Enter a number")
    .int("Enter a whole number")
    .min(1, `Enter a number from 1 to ${LIMITS.maxOrders}`)
    .max(LIMITS.maxOrders, `Enter a number from 1 to ${LIMITS.maxOrders}`),
  ttlMinutes: z
    .number("Enter a number of minutes")
    .int("Enter a whole number of minutes")
    .min(TTL_LIMITS.min, ttlRange)
    .max(TTL_LIMITS.max, ttlRange)
    .optional(),
});

export const OrderFormSchema = z.object({
  name: text("Name", LIMITS.name),
  order: text("Order", LIMITS.order),
});

export interface JoinOrderFormProps {
  code: string;
}

// The join form takes the order code or the whole share link; parseOrderId
// pulls the id out of either.
export const JoinOrderFormSchema = z.object({
  code: z
    .string()
    .trim()
    .min(1, "Order code is required")
    .refine(
      (value) => parseOrderId(value) !== undefined,
      "Enter the 5-character order code or the order link",
    ),
});
