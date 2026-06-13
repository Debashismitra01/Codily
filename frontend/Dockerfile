FROM node:18-alpine
WORKDIR /app
COPY package*.json ./
RUN npm ci --production
COPY . .
RUN npm run build
EXPOSE 3000
ENV NEXT_PUBLIC_API_URL http://host.docker.internal:55221
CMD ["npm","start"]
