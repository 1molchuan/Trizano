import { createContext } from "react";

/** Whether what renders is in the IDE window, where a tool's row in the chat opens the file it touched. */
export const InIdeWindow = createContext(false);
