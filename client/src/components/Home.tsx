import { Link } from "react-router";
import JoinOrderForm from "./JoinOrderForm";

// The landing page: start a new order run, or join one someone shared.
const Home = () => {
  return (
    <div className="flex flex-col space-y-8">
      <section className="flex flex-col space-y-4">
        <h2 className="text-2xl font-bold">Start an order run</h2>
        <p className="text-gray-700">
          Heading out for food? Create a run and share the link so others can
          add their orders.
        </p>
        <Link
          to="/create"
          className="bg-blue-500 text-white self-start py-2 px-4 rounded"
        >
          Create an order run
        </Link>
      </section>

      <div className="flex items-center text-gray-400 text-sm uppercase font-bold tracking-wider">
        <span className="flex-1 border-b-2 border-gray-200" />
        <span className="px-4">or</span>
        <span className="flex-1 border-b-2 border-gray-200" />
      </div>

      <section className="flex flex-col space-y-4">
        <h2 className="text-2xl font-bold">Join an order run</h2>
        <p className="text-gray-700">
          Got a code or link from a friend? Enter it to add your order.
        </p>
        <JoinOrderForm />
      </section>
    </div>
  );
};

export default Home;
