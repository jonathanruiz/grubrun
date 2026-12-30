import { Link } from "react-router";

type NotFoundProps = {
  title?: string;
  message?: string;
};

// Shown for any URL that doesn't match a route, and by pages whose resource
// doesn't exist (pass a title and message that say what's missing).
const NotFound = ({
  title = "Page not found",
  message = "This page doesn't exist. Check the link, or head back home to start or join an order run.",
}: NotFoundProps) => {
  return (
    <section className="flex flex-col space-y-4">
      <h2 className="text-2xl font-bold">{title}</h2>
      <p className="text-gray-700">{message}</p>
      <Link
        to="/"
        className="bg-blue-500 text-white self-start py-2 px-4 rounded"
      >
        Back to home
      </Link>
    </section>
  );
};

export default NotFound;
