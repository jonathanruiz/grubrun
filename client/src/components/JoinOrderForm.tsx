import { useState } from "react";
import { useNavigate } from "react-router";
import { useForm, SubmitHandler } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { JoinOrderFormSchema, JoinOrderFormProps } from "../models/schemas";
import { parseOrderId } from "../models/orderId";
import config from "../../config";

const API_BASE_URL = config.api.baseUrl;

const JoinOrderForm = () => {
  const navigate = useNavigate();
  // Shown when the run doesn't exist or the server can't be reached.
  const [submitError, setSubmitError] = useState<string>();
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm<JoinOrderFormProps>({
    resolver: zodResolver(JoinOrderFormSchema),
  });

  const submitForm: SubmitHandler<JoinOrderFormProps> = async ({ code }) => {
    setSubmitError(undefined);
    // The schema has already checked the code, so this is always defined.
    const orderId = parseOrderId(code)!;

    // Check the run exists before leaving the page, so a mistyped code gets
    // a message here rather than an empty order page.
    let res: Response;
    try {
      res = await fetch(
        `${API_BASE_URL}/api/getOrderRun?orderId=${encodeURIComponent(orderId)}`,
      );
    } catch (err) {
      console.error("Error was thrown:", err);
      setSubmitError("Couldn't reach the server. Try again.");
      return;
    }

    if (res.status === 404) {
      setSubmitError(`Order run ${orderId} not found.`);
      return;
    }
    if (!res.ok) {
      setSubmitError(`The server couldn't look up the run (${res.status}).`);
      return;
    }

    navigate(`/order/${orderId}`);
  };

  return (
    <form
      className="flex flex-col space-y-4"
      onSubmit={handleSubmit(submitForm)}
      autoComplete="off"
    >
      <label
        className="text-gray-500 text-sm uppercase font-bold tracking-wider"
        htmlFor="code"
      >
        Order code
      </label>
      <input
        id="code"
        className="border p-2"
        type="text"
        placeholder="Enter the order code or link"
        {...register("code")}
      />
      {errors.code && <p className="text-red-500">{errors.code.message}</p>}

      <button
        className="bg-blue-500 text-white self-start py-2 px-4 rounded disabled:opacity-50"
        type="submit"
        disabled={isSubmitting}
      >
        Join
      </button>
      {submitError && (
        <p className="text-red-500" role="alert">
          {submitError}
        </p>
      )}
    </form>
  );
};

export default JoinOrderForm;
