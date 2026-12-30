import { BrowserRouter as Router, Routes, Route, Link } from "react-router";
import Home from "./components/Home";
import OrderRunForm from "./components/OrderRunForm";
import OrderRunSubmitted from "./components/OrderRunSubmitted";
import OrderCollect from "./components/OrderCollect";
import NotFound from "./components/NotFound";

function App() {
  return (
    <Router>
      <div className="flex items-center justify-center py-12 px-4 sm:px-6 lg:px-8">
        <div className="max-w-md w-full space-y-8 text-left">
          <h1 className="text-3xl font-bold underline">
            <Link to="/">Grub Run</Link>
          </h1>
          <Routes>
            <Route path="/" element={<Home />} />
            <Route path="/create" element={<OrderRunForm />} />
            <Route
              path="/orderSubmitted/:orderId"
              element={<OrderRunSubmitted />}
            />
            <Route path="/order/:orderId" element={<OrderCollect />} />
            <Route path="*" element={<NotFound />} />
          </Routes>
        </div>
      </div>
    </Router>
  );
}

export default App;
