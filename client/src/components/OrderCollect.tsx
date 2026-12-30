import { useEffect, useRef, useState } from "react";
import { useParams } from "react-router";
import { useForm, SubmitHandler } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  LIMITS,
  OrderProps,
  OrderRunProps,
  OrderFormSchema,
} from "../models/schemas";
import config from "../../config";
import NotFound from "./NotFound";

const API_BASE_URL = config.api.baseUrl;

// Where the initial fetch of the run stands. Nothing renders until the run
// has loaded, so a missing run never flashes an empty order form.
type LoadState = "loading" | "loaded" | "notFound" | "error";

const OrderCollect = () => {
  const { orderId } = useParams<{ orderId: string }>();
  const wsRef = useRef<WebSocket>(undefined);
  const [orderRun, setOrderRun] = useState<OrderRunProps>();
  const [loadState, setLoadState] = useState<LoadState>("loading");

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<OrderProps>({
    resolver: zodResolver(OrderFormSchema),
  });

  // Derive maxReached from the order run we already have in state, during
  // render, so it stays in sync with the run (initial fetch or a WebSocket
  // update) without a state-setting effect.
  // @ts-expect-error - orderRun is not null
  const run = orderId ? orderRun?.[orderId] : undefined;
  // orders can be null for a run with no orders yet, so guard the access.
  const maxReached = !!run && (run.orders?.length ?? 0) >= run.max;

  useEffect(() => {
    const websocket = new WebSocket(config.wsUrl());

    websocket.onopen = () => {
      console.log("WebSocket connection opened");
      fetch(
        `${API_BASE_URL}/api/getOrderRun?orderId=${encodeURIComponent(orderId ?? "")}`,
        {
          method: "GET",
          headers: {
            "Content-Type": "application/json",
          },
        },
      )
        .then(async (res) => {
          // The server answers 404 for a run that doesn't exist; there are
          // no updates to wait for, so drop the socket too.
          if (res.status === 404) {
            setLoadState("notFound");
            websocket.close();
            return;
          }
          if (!res.ok) {
            throw new Error(`getOrderRun failed with status ${res.status}`);
          }
          setOrderRun(await res.json());
          setLoadState("loaded");
        })
        .catch((err) => {
          console.error("Error was thrown:", err);
          setLoadState("error");
        });
    };

    websocket.onmessage = (message) => {
      console.log("Received message:", message.data);
      const data = JSON.parse(message.data);
      setOrderRun((orderRun) => ({ ...orderRun, ...data }));
    };

    websocket.onclose = () => {
      console.log("WebSocket connection closed");
    };

    websocket.onerror = (error) => {
      console.log("WebSocket error:", error);
      // The run is fetched once the socket opens, so a socket that fails
      // first would otherwise leave the page loading forever.
      setLoadState((state) => (state === "loading" ? "error" : state));
    };

    wsRef.current = websocket;

    return () => {
      console.log("Closing WebSocket connection");
      websocket.close();
    };
  }, [orderId]);

  const submitForm: SubmitHandler<OrderProps> = async (data: OrderProps) => {
    console.log("Submitting order");
    const jsonData = {
      ...data,
      orderId: orderId,
    };

    // Add the orderId to the JSON data
    jsonData.orderId = orderId || "";

    // Check if orderId is defined
    if (orderId !== undefined) {
      // @ts-expect-error - Get the current OrderRun
      const currentOrderRun = orderRun[orderId];

      // Check if the currentOrderRun and its orders property are defined
      if (
        currentOrderRun &&
        currentOrderRun.orders &&
        currentOrderRun.orders.length >= currentOrderRun.max
      ) {
        alert("Maximum number of orders reached for this run.");
        return;
      }
    } else {
      alert("Order ID is not defined.");
      return;
    }

    if (wsRef.current) {
      wsRef.current.send(JSON.stringify(jsonData));
    }
  };

  // submitForm reads wsRef.current, but only when invoked by react-hook-form
  // at submit time (an event), never during render — so the ref read is safe
  // here despite react-hooks/refs flagging the ref passing through handleSubmit.
  // eslint-disable-next-line react-hooks/refs
  const onSubmit = handleSubmit(submitForm);

  if (loadState === "loading") {
    return null;
  }
  if (loadState === "notFound") {
    return (
      <NotFound
        title="Order run not found"
        message={`There's no order run with the code ${orderId}. Check the link, or head back home to start or join one.`}
      />
    );
  }
  if (loadState === "error") {
    return (
      <p className="text-red-500" role="alert">
        Couldn't load this order run. Try refreshing the page.
      </p>
    );
  }

  return (
    <>
      {maxReached ? (
        <h2 className="text-2xl font-bold">
          Maximum number of orders reached for this run.
        </h2>
      ) : (
        <>
          <h2 className="text-2xl font-bold">
            Place your order here for{" "}
            <span className="bg-blue-500 text-white p-2 rounded-lg">
              {/* @ts-expect-error - orderRun is not null */}
              {orderRun?.[orderId]?.location}
            </span>
          </h2>
          <p className="text-gray-500 text-sm mb-4">
            Order code:{" "}
            <code className="select-all font-mono font-bold text-gray-800 bg-gray-100 px-2 py-1 rounded">
              {orderId}
            </code>
          </p>
          <form
            className="flex flex-col space-y-4"
            onSubmit={onSubmit}
            autoComplete="off"
          >
            <label htmlFor="name">Name</label>
            <input
              className="border p-2"
              type="text"
              placeholder="Enter your name here"
              maxLength={LIMITS.name}
              {...register("name")}
            />
            {errors.name && (
              <p className="text-red-500">{errors.name.message}</p>
            )}

            <label htmlFor="order">Order</label>
            <input
              className="border p-2"
              type="text"
              placeholder="Enter your order here"
              maxLength={LIMITS.order}
              {...register("order")}
            />
            {errors.order && (
              <p className="text-red-500">{errors.order.message}</p>
            )}

            <button
              className="bg-blue-500 text-white self-start py-2 px-4 rounded"
              type="submit"
            >
              Submit
            </button>
          </form>
        </>
      )}

      <div className="pt-6 pb-8 mb-4 flex flex-col my-2">
        <div className="flex justify-between text-gray-500 text-md uppercase font-bold tracking-wider">
          <h3 className="text-gray-500 text-md uppercase font-bold tracking-wider">
            Orders
          </h3>
          <p>
            {/* @ts-expect-error - orderRun is not null */}
            {orderRun?.[orderId]?.orders?.length ?? 0}/
            {/* @ts-expect-error - orderRun is not null */}
            {orderRun?.[orderId]?.max}
          </p>
        </div>
        <table className="w-full">
          <thead>
            <tr className="text-left text-gray-500 text-sm uppercase font-bold tracking-wider">
              <th className="w-1/2 py-2">Name</th>
              <th className="w-1/2 py-2">Order</th>
            </tr>
          </thead>
          <tbody>
            {// @ts-expect-error - orderRun is not null
            orderRun?.[orderId]?.orders?.map((order: Order) => (
              <tr className="border-b-2 border-gray-200 py-2" key={order.name}>
                <td className="w-1/2 text-gray-700 text-sm py-2">
                  {order.name}
                </td>
                <td className="w-1/2 text-gray-700 text-sm py-2">
                  {order.order}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
};

export default OrderCollect;
