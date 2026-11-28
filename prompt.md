I need you to write a small project - ISS flight metrics collector and shower

3 containers there is

- ReversyProxy(take caddy) for https
- Project executable in go
- Database - take MySQL

For project
There's usecases

## Use Case Descriptions

The use case diagram represents a system that collects, processes, stores, and displays data. It contains three types of users and several use cases connected by <<include>> relationships.
1. Actors
   1. Unidentified User: A person who has not registered in the system and can initiate the registration process.
   2. Unauthenticated User: A person who has not yet been authenticated and can initiate authentication (authorization).
   3. Authenticated User: A person who has successfully authenticated and can view data for a specified time period and visualize it using a graph.
2. Use Cases
   Use case	Description
   Registration	Allows a new user to register in the system by providing the required information.
   Authentication (Authorization)	Allows a user to identify themselves and gain access to the system using authentication credentials.
   Write Data to the Database	Saves data to the database for subsequent storage and retrieval.
   Read Data from the Database	Retrieves previously stored data from the database.
   Get Collected Data	Obtains the collected data required for further processing and analysis.
   View Data for a Specified Time Period	Allows an authenticated user to view data collected within a selected time interval.
   Build a Graph	Creates a graphical representation of data for visualization and analysis.
   Get Missing Data	Identifies missing or unavailable data in the collected dataset.
   Average the Received Data	Calculates average values from the received data to provide a more representative view of the dataset.
   Retrieve Data from an External API	Requests and retrieves data from an external application programming interface (API).
   Preprocess the Received Data	Processes and prepares retrieved data for further use, potentially including cleaning, transformation, or normalization.
3. Use Case Relationships
   The diagram uses <<include>> relationships, which indicate that one use case always incorporates the behavior of another use case as part of its execution.
   - Registration includes Write Data to the Database, because registration information must be saved.
   - Authentication (Authorization) includes Read Data from the Database, because the system retrieves stored information to verify the user's credentials.
   - Get Collected Data includes Read Data from the Database, because stored data is retrieved for further processing.
   - View Data for a Specified Time Period includes Get Collected Data, because the system needs collected data to display the requested time interval.
   - View Data for a Specified Time Period includes Build a Graph, allowing the user to visualize the selected data.
   - Get Missing Data includes Write Data to the Database, as indicated by the diagram, presumably to store the resulting or recovered data.
   - Get Missing Data includes Average the Received Data, which may be used to estimate or replace missing values.
   - Get Missing Data includes Retrieve Data from an External API, allowing the system to obtain additional data from an external source.
   - Get Missing Data includes Preprocess the Received Data, preparing external or recovered data for subsequent use.
4. Overall System Workflow
   The system operates as follows:
   1. A new user registers, and their information is saved in the database.
   2. A registered user authenticates, and the system reads the necessary information from the database.
   3. An authenticated user selects a time period for viewing data.
   4. The system retrieves the collected data and displays it, optionally building a graph.
   5. If data is missing, the system retrieves additional data from an external API, preprocesses it, and may calculate average values.
   6. The resulting data is stored in the database for subsequent use.
      Important modeling note: The diagram's <<include>> relationships imply mandatory behavior, not optional behavior. If retrieving data from an external API and calculating averages happen only when missing data is detected, those relationships may be better represented using conditional behavior or an <<extend>> relationship, depending on the intended design. Also, the diagram should clarify whether registration and authentication are permitted to write or read the database directly, or whether those operations are handled by separate services.

There's components
## Component Diagram Description

The component diagram represents the architecture of a data-processing system. It consists of several software modules responsible for user authentication, data storage, data retrieval, data processing, API integration, and data visualization.

### 1. Components

| Component                              | Description                                                                                                                                                                       |
| -------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Data Display Module                    | Displays processed data to the user in a suitable visual format, such as graphs or charts.                                                                                        |
| Data Reading Module                    | Retrieves data from the database through the database interaction module and provides it to the data display module for visualization.                                            |
| Registration and Authentication Module | Handles user registration and authentication, verifying user credentials and managing access to the system.                                                                       |
| Database Interaction Module            | Acts as an intermediary between the system's other modules and the database. It manages database operations, including reading, writing, and retrieving user-related information. |
| Data Storage Module                    | Saves processed data in the database through the database interaction module.                                                                                                     |
| Data Processing Module                 | Processes collected data and prepares it for further use by other system components.                                                                                              |
| API Module                             | Communicates with external APIs to obtain raw data from external sources.                                                                                                         |
| Data Preprocessing Module              | Retrieves raw data from the API module and performs preliminary processing to prepare it for subsequent data processing.                                                          |

### 2. Relationships Between Components

The diagram illustrates the following dependencies and interactions between the components:

1. Data Display Module → Data Reading Module: The display module uses the reading module to obtain data for graph generation.
2. Data Reading Module → Database Interaction Module: The reading module requests data from the database interaction module.
3. Registration and Authentication Module → Database Interaction Module: The authentication module uses the database interaction module to access and manage user information.
4. Data Storage Module → Database Interaction Module: The storage module sends processed data to the database interaction module for saving.
5. Data Storage Module → Data Processing Module: The storage module receives processed data from the data processing module for storage.
6. Data Processing Module → Data Preprocessing Module: The processing module receives preprocessed data from the preprocessing module.
7. Data Preprocessing Module → API Module: The preprocessing module obtains raw data through the API module.
8. API Module → Database Interaction Module: The API module is connected to the database interaction module, although the diagram does not explicitly label the purpose of this dependency.

### 3. Overall Component Workflow

The system's operation can be described as follows:

1. A user registers or authenticates through the registration and authentication module.
2. The module accesses the database interaction module to manage or verify the user's information.
3. The API module retrieves raw data from external sources.
4. The preprocessing module prepares the retrieved data for further processing.
5. The data processing module performs the required transformations and calculations.
6. The data storage module saves the processed data through the database interaction module.
7. When a user requests a graph, the data reading module retrieves the required data from the database.
8. The data display module uses the retrieved data to generate and display the graph.

### 4. Architectural Summary

The component diagram separates the system into distinct modules, each responsible for a specific function. This modular architecture improves maintainability, simplifies testing, and allows individual components to be modified without requiring extensive changes throughout the system.

One detail worth checking: the diagram shows a dependency from the API Module to the Database Interaction Module, but its purpose is not labeled. If the API module only retrieves external data, the data-processing or storage modules would typically handle persistence through the database interaction module. Clarifying that dependency would make the architecture easier to understand.

And sequence of getting plot

## Sequence Diagram Description: Plotting data
The sequence diagram illustrates the process of displaying a graph to an authenticated user. It shows how the user, the data display module, the data reading module, and the database interaction module communicate to retrieve the required data and display the resulting graph.
1. Participants
   1. Authenticated User: Initiates a request to obtain a graph and receives the generated visualization.
   2. Data Display Module: Receives the user's request, requests the necessary data, and displays the graph to the user.
   3. Data Reading Module: Retrieves the prepared data required to generate the graph.
   4. Database Interaction Module: Provides the ready-to-use data requested by the data reading module.
2. Sequence of Operations
   1. Request Graph (1): The authenticated user sends a request to the data display module to obtain a graph.
   2. Request Data for Graph (1.1): The data display module requests the data required to generate the graph from the data reading module.
   3. Retrieve Ready Data (1.1.1): The data reading module requests the prepared data from the database interaction module.
   4. Return Ready Data (1.1.2): The database interaction module returns the prepared data to the data reading module.
   5. Return Data for Graph (1.2): The data reading module sends the retrieved data to the data display module.
   6. Display Graph (1.3): The data display module generates the graph based on the received data and displays it to the authenticated user.
3. Overall Workflow
   The process begins when an authenticated user requests a graph. The data display module forwards a request for the necessary data to the data reading module, which retrieves the ready-to-use data through the database interaction module. The retrieved data is then returned to the data display module, which generates and displays the graph to the user.
4. Purpose of the Diagram
   The sequence diagram demonstrates the order of interactions between the system's components during graph generation. It clarifies the responsibilities of each module and shows how data moves from the database to the user interface.
   The key principle is the separation of responsibilities: the data reading module retrieves data, while the data display module uses that data to generate and present the graph. This keeps the system modular and easier to maintain.

## Sequence Diagram Description: Background Data Collection

The sequence diagram illustrates the process of collecting, processing, and storing data in real time. It shows how the data storage module, database interaction module, data processing module, data preprocessing module, and API module interact to obtain raw data, transform it into processed data, and save the results in the database.

### 1. Participants

1. Data Storage Module: Receives processed data and initiates its storage in the database.
2. Database Interaction Module: Handles database operations and confirms that the processed data has been saved.
3. Data Processing Module: Requests preprocessed data, performs the required processing, and returns the resulting processed data to the storage module.
4. Data Preprocessing Module: Retrieves raw data from the API module and prepares it for further processing.
5. API Module: Provides raw data from an external source through an API.

### 2. Sequence of Operations

The diagram describes the following steps within a continuous loop labeled “Real-Time Data Collection”:

1. Request Processed Data (1): The data storage module requests processed data from the data processing module.
2. Request Preprocessed Data (1.1): The data processing module requests preprocessed data from the data preprocessing module.
3. Retrieve Raw Data (1.1.1): The data preprocessing module requests raw data from the API module.
4. Return Raw Data (1.1.2): The API module returns the raw data to the data preprocessing module.
5. Return Preprocessed Data (1.2): The data preprocessing module processes the raw data and returns the preprocessed data to the data processing module.
6. Return Processed Data (1.3): The data processing module performs further processing and sends the resulting processed data to the data storage module.
7. Save Processed Data (2): The data storage module sends the processed data to the database interaction module for storage.
8. Confirm Storage (2.1): The database interaction module confirms that the data has been saved and returns the confirmation to the data storage module.

### 3. Overall Workflow

The process runs continuously in the background. During each iteration, the system retrieves raw data from an external API, preprocesses it, performs further processing, and stores the final results in the database. The database interaction module then confirms successful storage.

This allows the system to maintain an up-to-date dataset that can later be retrieved for visualization, analysis, or other operations.

### 4. Purpose of the Diagram

The sequence diagram demonstrates the flow of data through the system during background collection. It clarifies the responsibilities of each module and illustrates how raw external data becomes processed information that is stored for later use.

Key principle: Data acquisition, preprocessing, processing, and storage are handled by separate modules. This separation improves maintainability and makes it easier to modify individual stages without redesigning the entire system.


# Key notes 
## Plotting - I'm looking for something simple and configurable to show plots on web page
## API 
### Requirements
#### Authentication
Currently there is no authentication required for accessing the WTIA REST API, but some endpoints likely will allow for authentication in the future. In the meantime, please note the rate limits below.

#### Rate Limiting
Currently requests are limited to roughly 1 per second. You can keep track of your usage by looking at the X-Rate-Limit headers returned in each response.

#### Responses
Some notes on responses from this API:

All responses default to JSON format, and only some endpoints will support other formats.
If you want to easily visualize a json response in a browser, you can use the parameter indent=4 to indent responses with 4 spaces.
All successful requests will have a 2XX response code. Error responses will have the appropriate HTTP code (something other than 2XX), along with error and status properties in the object.
If you need to suppress non-2XX response codes, you can include the optional parameter suppress_response_codes=true. This will tell the API to always return a 200 response, and you can inspect the response for an error property.

#### Response example
- https://api.wheretheiss.at/v1/satellites/25544
- 25544 - is the only supportible code for ISS for now
```json
{
"name": "iss",
"id": 25544,
"latitude": 50.11496269845,
"longitude": 118.07900427317,
"altitude": 408.05526028199,
"velocity": 27635.971970874,
"visibility": "daylight",
"footprint": 4446.1877699772,
"timestamp": 1364069476,
"daynum": 2456375.3411574,
"solar_lat": 1.3327003598631,
"solar_lon": 238.78610691196,
"units": "kilometers"
}
```


## Database
Create MySQL DB migrations:
- CREATE TABLE `User` (id int(10) NOT NULL AUTO_INCREMENT, name varchar(255), password varchar(255), registration_time timestamp NULL, PRIMARY KEY (id));
- CREATE TABLE Measurment (timestamp timestamp NOT NULL, altitude_raw float, altitude float, longitude_raw float, longitude float, latitude_raw float, latitude float, velocity_raw float, velocity float, PRIMARY KEY (timestamp));

Data should be encrypted and only accessible with auth info configured for my service
