import { useState } from "react";
import { useNavigate } from "react-router";
import { useForm, SubmitHandler } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  LIMITS,
  TTL_LIMITS,
  OrderRunFormSchema,
  OrderRunFormProps,
} from "../models/schemas";
import config from "../../config";

const API_BASE_URL = config.api.baseUrl;

const OrderRunForm = () => {
  const navigate = useNavigate();
  // Shown when the server refuses the run or can't be reached.
  const [submitError, setSubmitError] = useState<string>();
  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<OrderRunFormProps>({
    resolver: zodResolver(OrderRunFormSchema),
    defaultValues: { ttlMinutes: TTL_LIMITS.default },
  });

  const submitForm: SubmitHandler<OrderRunFormProps> = async (
    data: OrderRunFormProps
  ) => {
    setSubmitError(undefined);
    let res: Response;
    try {
      res = await fetch(`${API_BASE_URL}/api/createOrder`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        body: JSON.stringify(data), // Convert the JavaScript object to a JSON string
      });
    } catch (err) {
      console.error("Error was thrown:", err);
      setSubmitError("Couldn't reach the server. Try again.");
      return;
    }

    // The server checks the same limits as the form; if it still refuses the
    // run, show its reason (plain text, e.g. "name is required").
    if (!res.ok) {
      const reason = (await res.text()).trim();
      setSubmitError(reason || `The server refused the run (${res.status}).`);
      return;
    }

    const response = await res.json();
    navigate(`/orderSubmitted/${response.orderId}`, { state: response });
  };

  return (
    <form
      className="flex flex-col space-y-4"
      onSubmit={handleSubmit(submitForm)}
      autoComplete="off"
    >
      <h2 className="text-2xl font-bold">Order Run Form</h2>
      <label
        className="text-gray-500 text-sm uppercase font-bold tracking-wider"
        htmlFor="name"
      >
        Name
      </label>
      <input
        className="border p-2"
        type="text"
        placeholder="Enter your name here"
        maxLength={LIMITS.name}
        {...register("name")}
      />
      {errors.name && <p className="text-red-500">{errors.name.message}</p>}

      <label
        className="text-gray-500 text-sm uppercase font-bold tracking-wider"
        htmlFor="email"
      >
        Email
      </label>
      <input
        className="border p-2"
        type="text"
        placeholder="Enter your email here"
        maxLength={LIMITS.email}
        {...register("email")}
      />
      {errors.email && <p className="text-red-500">{errors.email.message}</p>}

      <label
        className="text-gray-500 text-sm uppercase font-bold tracking-wider"
        htmlFor="locaiton"
      >
        Where are you going?
      </label>
      <input
        className="border p-2"
        type="text"
        placeholder="Enter location here"
        maxLength={LIMITS.location}
        {...register("location")}
      />
      {errors.location && (
        <p className="text-red-500">{errors.location.message}</p>
      )}

      <label
        className="text-gray-500 text-sm uppercase font-bold tracking-wider"
        htmlFor="max"
      >
        Maximum Order Size
      </label>
      <input
        className="border p-2"
        type="number"
        placeholder="Enter maximum order size"
        {...register("max", { valueAsNumber: true })}
      />
      {errors.max && <p className="text-red-500">{errors.max.message}</p>}

      <label
        className="text-gray-500 text-sm uppercase font-bold tracking-wider"
        htmlFor="ttlMinutes"
      >
        Open for (minutes)
      </label>
      <input
        className="border p-2"
        type="number"
        placeholder="Enter minutes the run stays open"
        {...register("ttlMinutes", { valueAsNumber: true })}
      />
      <p className="text-gray-500 text-sm">
        How long people have to add their orders: {TTL_LIMITS.min} to{" "}
        {TTL_LIMITS.max} minutes (up to 24 hours).
      </p>
      {errors.ttlMinutes && (
        <p className="text-red-500">{errors.ttlMinutes.message}</p>
      )}

      <button
        className="bg-blue-500 text-white self-start py-2 px-4 rounded"
        type="submit"
      >
        Submit
      </button>
      {submitError && (
        <p className="text-red-500" role="alert">
          {submitError}
        </p>
      )}
    </form>
  );
};

export default OrderRunForm;
