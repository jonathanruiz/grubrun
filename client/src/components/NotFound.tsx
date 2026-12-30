import { Link } from "react-router";

// Shown for any URL that doesn't match a route.
const NotFound = () => {
  return (
    <section className="flex flex-col space-y-4">
      <h2 className="text-2xl font-bold">Page not found</h2>
      <p className="text-gray-700">
        This page doesn't exist. Check the link, or head back home to start or
        join an order run.
      </p>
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
