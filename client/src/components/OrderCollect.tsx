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
import { useCountdown } from "../hooks/useCountdown";
import { formatCloseTime, formatRemaining } from "../models/time";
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
  // The run stops taking orders at expiresAt; the server drops any sent
  // after it, so the form goes away then too.
  const { remainingMs, closed } = useCountdown(run?.expiresAt);
  const closesAt = run?.expiresAt ? new Date(run.expiresAt) : undefined;

  useEffect(() => {
    // Set on cleanup so a fetch that settles after unmount, or after orderId
    // changes, doesn't touch state.
    let ignore = false;

    // Open the socket and fetch the run in parallel rather than waiting for
    // the socket first: the page renders as soon as the fetch lands. The
    // server sends each new socket a snapshot once it is registered, so no
    // update is lost between the fetch and the subscription.
    const websocket = new WebSocket(config.wsUrl());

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
        if (ignore) return;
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
        const data = await res.json();
        if (ignore) return;
        // Socket data is never older than the fetch (the snapshot is taken
        // after the socket is registered, and every later change is
        // broadcast), so keep it if it has already arrived.
        setOrderRun((orderRun) =>
          // @ts-expect-error - orderRun is not null
          orderId && orderRun?.[orderId] ? orderRun : { ...orderRun, ...data },
        );
        setLoadState("loaded");
      })
      .catch((err) => {
        if (ignore) return;
        console.error("Error was thrown:", err);
        setLoadState("error");
      });

    websocket.onopen = () => {
      console.log("WebSocket connection opened");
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
      // The page renders from the fetch, so a socket failure only stops
      // live updates; it doesn't hide a run that loaded fine.
      console.log("WebSocket error:", error);
    };

    wsRef.current = websocket;

    return () => {
      ignore = true;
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

    // The run may have closed while the order was being typed.
    if (closed) {
      alert("This run is closed.");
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
        message={`There's no order run with the code ${orderId}. It may have closed and been removed, or the link may be wrong. Head back home to start or join one.`}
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
      ) : closed ? (
        <>
          <h2 className="text-2xl font-bold">This run is closed.</h2>
          {closesAt && (
            <p className="text-gray-500">
              It stopped taking orders at {formatCloseTime(closesAt)}.
            </p>
          )}
        </>
      ) : (
        <>
          <h2 className="text-2xl font-bold mb-0">
            Order code:{" "}
            <code className="text-gray-800 bg-gray-100 p-2 rounded-lg">
              {orderId}
            </code>
          </h2>
          <h2 className="text-2xl font-bold">
            Place your order here for{" "}
            <span className="bg-blue-500 text-white p-2 rounded-lg">
              {/* @ts-expect-error - orderRun is not null */}
              {orderRun?.[orderId]?.location}
            </span>
          </h2>
          {closesAt && remainingMs !== undefined && (
            <p className="text-gray-700" role="timer">
              Closes at{" "}
              <time dateTime={run?.expiresAt} className="font-bold">
                {formatCloseTime(closesAt)}
              </time>{" "}
              · <span className="font-bold">{formatRemaining(remainingMs)}</span>{" "}
              left
            </p>
          )}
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
