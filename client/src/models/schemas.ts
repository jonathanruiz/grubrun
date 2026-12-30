import { z } from "zod";
import { parseOrderId } from "./orderId";

export interface OrderRunFormProps {
  name: string;
  email: string;
  location: string;
  max: number;
}

export interface OrderRunProps {
  orderId: string;
  name: string;
  email: string;
  location: string;
  max: number;
  orders: OrderProps[];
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

// A required text field, trimmed, at most `max` characters.
const text = (field: string, max: number) =>
  z
    .string()
    .trim()
    .min(1, `${field} is required`)
    .max(max, `${field} must be at most ${max} characters`);

export const OrderRunFormSchema = z.object({
  name: text("Name", LIMITS.name),
  email: text("Email", LIMITS.email).pipe(z.email("Invalid email address")),
  location: text("Location", LIMITS.location),
  max: z
    .number("Enter a number")
    .int("Enter a whole number")
    .min(1, `Enter a number from 1 to ${LIMITS.maxOrders}`)
    .max(LIMITS.maxOrders, `Enter a number from 1 to ${LIMITS.maxOrders}`),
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
